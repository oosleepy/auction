// Package handler deals with handler
package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	auctionstate "auction/internal/auction"
	auth "auction/internal/auth"
	"auction/internal/models"

	"github.com/gorilla/websocket"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"
)

type App struct {
	Redisconn     *redis.Client
	Mutexbid      map[string]*sync.Mutex // common and used by both /bid and /setbid to control race conditions for 3 cases -> (/bid , bid)(/setbid ,/setbid) (/bit , /setbid)
	Cancel        map[string]context.CancelFunc
	Pgconn        *pgxpool.Pool
	Metamutex     sync.Mutex                   //meta check if mutexbid is already exists or not
	Connectionmap map[string][]*websocket.Conn //used to create a list of connection for a certain auction for websocket ie [auctioname] = [coonection1,connection2....]
	Realtimemutex map[string]*sync.Mutex       //common and used by both /ws and /bid to control the write and read of the connectionmap array without panic
	MetaRealmutex sync.Mutex
}

//idea behind exit
//run go routine of exit for each auction
//and set case 1 as if time finished then do the postgres thingy and etc
//case 2 would be if cancel functio is called then run the return

func (a *App) exitwriteroutine(ctx context.Context, endsAt time.Time, name, namespace string) {
	timer := time.NewTimer(time.Until(endsAt))
	defer timer.Stop()
	select {

	//CASE 1 -> Auction ended or expiry is done
	case <-timer.C:
		mutex := a.bidMutex(name)
		mutex.Lock()
		defer mutex.Unlock()
		if ctx.Err() != nil {
			return
		}
		bidAmt, err := a.Redisconn.Get(context.Background(), namespace+"bid").Result()
		if err != nil {
			log.Printf("read expiring auction bid: %v", err)
			return
		}
		bidName, err := a.Redisconn.Get(context.Background(), namespace+"name").Result()
		if err != nil {
			log.Printf("read expiring auction name: %v", err)
			return
		}
		id, err := a.Redisconn.Get(context.Background(), namespace+"winner").Int()
		if err != nil {
			log.Printf("read expiring auction winner: %v", err)
			return
		}
		amount, err := strconv.Atoi(bidAmt)
		if err != nil {
			log.Printf("invalid auction amount %q: %v", bidAmt, err)
			return
		}
		tx, err := a.Pgconn.Begin(context.Background())
		if err != nil {
			log.Printf("begin auction settlement: %v", err)
			return
		}
		defer tx.Rollback(context.Background())
		if _, err = tx.Exec(context.Background(), "INSERT INTO bid_history (bid_name,bidamt,winner) VALUES ($1,$2,$3)", bidName, bidAmt, id); err != nil {
			log.Printf("save auction history: %v", err)
			return
		}
		if _, err = tx.Exec(context.Background(), "UPDATE users SET totalbid = totalbid + $1 WHERE id = $2", amount, id); err != nil {
			log.Printf("update winner total: %v", err)
			return
		}
		if err = tx.Commit(context.Background()); err != nil {
			log.Printf("commit auction settlement: %v", err)
			return
		}
		if err := a.Redisconn.Del(context.Background(), namespace+"bid", namespace+"name", namespace+"winner", namespace+"start", namespace+"end_at").Err(); err != nil {
			log.Printf("clear expired auction: %v", err)
		}

	//Case 2 -> If cancel function is called ie the already running so overwrite case then this happens
	case <-ctx.Done():
		return
	}
}

var upgrader = websocket.Upgrader{}

// Ws fucntion just creates the connection and appends it thats it no writing to display
func (a *App) Ws(w http.ResponseWriter, r *http.Request) {

	queryauction := r.URL.Query().Get("name") //request's url's query that is name=?

	if queryauction == "" {
		http.Error(w, "auction name is required", http.StatusBadRequest)
		return
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		http.Error(w, "failed to create conneciton", http.StatusBadGateway)
		return
	}

	mutex := a.realtimeMutex(queryauction)
	mutex.Lock()
	a.Connectionmap[queryauction] = append(a.Connectionmap[queryauction], conn)
	mutex.Unlock()
	defer func() {
		mutex.Lock()
		connections := a.Connectionmap[queryauction]
		for i, current := range connections {
			if current == conn {
				a.Connectionmap[queryauction] = append(connections[:i], connections[i+1:]...)
				break
			}
		}
		mutex.Unlock()
		_ = conn.Close()
	}()
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			return
		}
	}
}

func (a *App) realtimeMutex(name string) *sync.Mutex {
	a.MetaRealmutex.Lock()
	defer a.MetaRealmutex.Unlock()
	if a.Realtimemutex[name] == nil {
		a.Realtimemutex[name] = &sync.Mutex{}
	}
	return a.Realtimemutex[name]
}

func (a *App) bidMutex(name string) *sync.Mutex {
	a.Metamutex.Lock()
	defer a.Metamutex.Unlock()
	if a.Mutexbid[name] == nil {
		a.Mutexbid[name] = &sync.Mutex{}
	}
	return a.Mutexbid[name]
}

func decodeJSON(w http.ResponseWriter, r *http.Request, value any) bool {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return false
	}
	defer r.Body.Close()
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		http.Error(w, "invalid JSON request", http.StatusBadRequest)
		return false
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		http.Error(w, "request must contain one JSON object", http.StatusBadRequest)
		return false
	}
	return true
}

func userID(r *http.Request) (int, bool) {
	id, ok := r.Context().Value("userid").(int)
	return id, ok && id > 0
}

func (a *App) Getbid(w http.ResponseWriter, r *http.Request) {
	var Response models.GetBidResponse
	var Request models.GetBidRequest
	if r.Method != http.MethodGet && !decodeJSON(w, r, &Request) {
		return
	}
	if r.Method == http.MethodGet {
		Request.Name = r.URL.Query().Get("name")
	}
	if strings.TrimSpace(Request.Name) == "" {
		http.Error(w, "auction name is required", http.StatusBadRequest)
		return
	}

	namespace := "auction:" + Request.Name + ":" //this is done for redis so that we can idetify for which auction in redis
	endcheck, err := a.Redisconn.Get(r.Context(), namespace+"start").Result()
	if err != nil && err != redis.Nil {
		http.Error(w, "auction storage error", http.StatusServiceUnavailable)
		return
	}

	//3 case -> active , not started , ended
	if endcheck == "active" {
		bid, err := a.Redisconn.Get(r.Context(), namespace+"bid").Result()
		if err != nil {
			http.Error(w, "auction unavailable", http.StatusServiceUnavailable)
			return
		}
		name, err := a.Redisconn.Get(r.Context(), namespace+"name").Result()
		if err != nil {
			http.Error(w, "auction unavailable", http.StatusServiceUnavailable)
			return
		}
		Response.Bid = bid
		Response.Name = name
		endAt, endErr := a.Redisconn.Get(r.Context(), namespace+"end_at").Int64()
		if endErr == nil {
			Response.EndsAt = endAt
		} else if endErr != redis.Nil {
			http.Error(w, "auction storage error", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(&Response); err != nil {
			log.Printf("write auction response: %v", err)
		}
	} else {
		var name string
		err := a.Pgconn.QueryRow(r.Context(), "SELECT bid_name FROM bid_history WHERE bid_name = $1 LIMIT 1", Request.Name).Scan(&name)
		if err == pgx.ErrNoRows {
			http.Error(w, "Auction not started", http.StatusServiceUnavailable)
			return
		} else if err == nil {
			http.Error(w, "Auction ended", http.StatusNotFound)
			return
		} else {
			http.Error(w, "Database error", http.StatusInternalServerError)
			return
		}
	}
}

func (a *App) Bid(w http.ResponseWriter, r *http.Request) {
	var UserBody models.UserBidRequest
	if !decodeJSON(w, r, &UserBody) {
		return
	}
	if strings.TrimSpace(UserBody.Name) == "" {
		http.Error(w, "auction name is required", http.StatusBadRequest)
		return
	}
	userbid, err := strconv.Atoi(UserBody.Bid) // converting string to int
	if err != nil || userbid <= 0 {            //if error shows bad request
		http.Error(w, "error conversion", http.StatusBadRequest)
		return
	}
	namespace := "auction:" + UserBody.Name + ":"

	//meta lock for checing if a mutex for the auction already exists or not if not we create one
	mutex := a.bidMutex(UserBody.Name)
	mutex.Lock()
	defer mutex.Unlock()
	highestbidValue, getErr := a.Redisconn.Get(r.Context(), namespace+"bid").Result()
	highestbid, err := strconv.Atoi(highestbidValue)
	if getErr != nil && getErr != redis.Nil {
		http.Error(w, "auction storage error", http.StatusServiceUnavailable)
		return
	}
	if getErr == redis.Nil || err != nil { // if its not nil -> no value really -> that happens when bid doesnt exist -> start/end
		http.Error(w, "Auction ended/not started ", http.StatusNotFound)
		return
	}
	id, ok := userID(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	winnerID, err := a.Redisconn.Get(r.Context(), namespace+"winner").Int()
	if err != nil {
		http.Error(w, "auction storage error", http.StatusServiceUnavailable)
		return
	}
	var endsAt time.Time
	endAtMillis, err := a.Redisconn.Get(r.Context(), namespace+"end_at").Int64()
	if err == nil {
		endsAt = time.UnixMilli(endAtMillis)
	} else if err != redis.Nil {
		http.Error(w, "auction storage error", http.StatusServiceUnavailable)
		return
	}
	next, err := (auctionstate.State{CurrentBid: highestbid, WinnerID: winnerID, EndsAt: endsAt}).PlaceBid(userbid, id, time.Now())
	if errors.Is(err, auctionstate.ErrBidTooLow) {
		w.WriteHeader(http.StatusConflict)
		return
	}
	if errors.Is(err, auctionstate.ErrEnded) {
		http.Error(w, "Auction has ended", http.StatusGone)
		return
	}
	if err != nil {
		http.Error(w, "invalid bid", http.StatusBadRequest)
		return
	}
	pipe := a.Redisconn.TxPipeline()
	pipe.Set(r.Context(), namespace+"bid", strconv.Itoa(next.CurrentBid), 0)
	pipe.Set(r.Context(), namespace+"winner", next.WinnerID, 0)
	if _, err := pipe.Exec(r.Context()); err != nil {
		http.Error(w, "auction storage error", http.StatusServiceUnavailable)
		return
	}

	//make changes to the websocker connection of this auction
	wsReponse := models.GetBidResponse{Name: UserBody.Name, Bid: strconv.Itoa(next.CurrentBid)}
	mutex = a.realtimeMutex(UserBody.Name)
	mutex.Lock()
	defer mutex.Unlock()

	//go thru the connection map list of this aucciton name ie [auctioname] = [connection1,connection2,....]
	for _, conn := range a.Connectionmap[UserBody.Name] {
		if err := conn.WriteJSON(wsReponse); err != nil {
			log.Printf("write websocket update: %v", err)
		}
	}
	w.WriteHeader(http.StatusAccepted)
}

func (a *App) Setbid(w http.ResponseWriter, r *http.Request) {
	var setredis models.Setredis
	if !decodeJSON(w, r, &setredis) {
		return
	}
	setredis.Name = strings.TrimSpace(setredis.Name)
	if setredis.Name == "" || len(setredis.Name) > 50 || strings.Contains(setredis.Name, ":") || setredis.Expiry <= 0 || setredis.Expiry > 31536000 || setredis.Bid == "" {
		http.Error(w, "name, positive bid, and positive time are required", http.StatusBadRequest)
		return
	}
	if bid, err := strconv.Atoi(setredis.Bid); err != nil || bid <= 0 {
		http.Error(w, "bid must be a positive integer", http.StatusBadRequest)
		return
	}
	owner, ok := userID(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	//this mutex is to initialize our set biding mutex
	//liek if ak47 bid is being set then ->
	//check mutex[ak47] exist if not then make mutex thats what this below mutex does
	//using mutex to lock the setting of bids to bypass or like a fix/remedy for  race condition
	mutex := a.bidMutex(setredis.Name)
	mutex.Lock()
	defer mutex.Unlock() //defer makes it such that the following has to execute then the defer line

	//Cancel function is implemented here so that using the context the bid created would be deleted from redis after the expiry time

	//check if cancel function for the auction exist if it does exist then cancel it
	//this case is like when i already have a ak47 auction runnign and i create another a47 auction which i overwrite for this i need to stop the previous expirty that is this
	if a.Cancel[setredis.Name] != nil {
		a.Cancel[setredis.Name]()
	}

	//create a ctx and cancel function
	ctx, cancel := context.WithCancel(context.Background())
	a.Cancel[setredis.Name] = cancel //put cancel function in [auctionname] = CancelFunc

	//namespace is used to identify which auction is which its bascially auction:name:key
	expiry := setredis.Expiry
	endsAt := time.Now().Add(time.Duration(expiry) * time.Second)
	endsAtMillis := endsAt.UnixMilli()
	namespace := "auction:" + setredis.Name + ":"
	pipe := a.Redisconn.TxPipeline()
	pipe.Set(r.Context(), namespace+"name", setredis.Name, 0)
	pipe.Set(r.Context(), namespace+"bid", setredis.Bid, 0)
	pipe.Set(r.Context(), namespace+"winner", owner, 0)
	pipe.Set(r.Context(), namespace+"start", "active", 0)
	pipe.Set(r.Context(), namespace+"end_at", endsAtMillis, 0)
	if _, err := pipe.Exec(r.Context()); err != nil {
		cancel()
		http.Error(w, "auction storage error", http.StatusServiceUnavailable)
		return
	}

	//Routine to end the auction after expirty -> by using ctx's cancel
	//ctx is send to go routine to stop the routine/func if cacnel funciton for the already running overwrite case is found or called
	go a.exitwriteroutine(ctx, endsAt, setredis.Name, namespace)
	w.WriteHeader(http.StatusCreated)
}

func (a *App) Listactive(w http.ResponseWriter, r *http.Request) {

	//creates a list of auction names that are starting with auction and ending with start -> this gives all auction names that is active
	auctionlist, err := a.Redisconn.Keys(r.Context(), "auction:*:start").Result()
	if err != nil {
		http.Error(w, "auction storage error", http.StatusServiceUnavailable)
		return
	}
	var namelist []string

	for _, key := range auctionlist {
		parts := strings.Split(key, ":")
		if len(parts) == 3 {
			namelist = append(namelist, strings.Join(parts[1:len(parts)-1], ":"))
		}
	}
	// if exist thenshow if not it become empty
	activelist := models.ActiveListResponse{
		ActiveList: namelist,
	}

	if err := json.NewEncoder(w).Encode(activelist); err != nil {
		log.Printf("write active auction list: %v", err)
	}
}

func (a *App) Listhistory(w http.ResponseWriter, r *http.Request) {
	auctionlist, err := a.Pgconn.Query(r.Context(), "SELECT bid_name,bidamt,winner,created_at FROM bid_history ORDER BY created_at DESC")
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	defer auctionlist.Close()

	var perrowstruct models.ListHistoryPerRow
	var history models.ListHistoryResponse
	for auctionlist.Next() {
		err := auctionlist.Scan(&perrowstruct.Bidname, &perrowstruct.Bidamt, &perrowstruct.UserID, &perrowstruct.Createdat)
		if err != nil {
			http.Error(w, "Database error", http.StatusInternalServerError)
			return
		}
		history = append(history, perrowstruct)
	}

	if err := auctionlist.Err(); err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	if err := json.NewEncoder(w).Encode(history); err != nil {
		log.Printf("write auction history: %v", err)
	}
}

func (a *App) Register(w http.ResponseWriter, r *http.Request) {
	var Request models.UserRequest
	if !decodeJSON(w, r, &Request) {
		return
	}
	Request.Username = strings.TrimSpace(Request.Username)
	if Request.Username == "" || len(Request.Username) > 50 || len(Request.Password) < 8 || len(Request.Password) > 72 {
		http.Error(w, "username (1-50 chars) and password (8-72 bytes) are required", http.StatusBadRequest)
		return
	}

	hashpassword, err := bcrypt.GenerateFromPassword([]byte(Request.Password), bcrypt.DefaultCost) //this is like 60 long not 50 so password hash has to be above 60
	if err != nil {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}

	//existing username check
	var check string
	exist := a.Pgconn.QueryRow(r.Context(), "SELECT username FROM users WHERE username = $1", Request.Username).Scan(&check)
	if exist == nil {
		http.Error(w, "Username already exists", http.StatusConflict)
		return
	}
	if exist != pgx.ErrNoRows {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}

	//inserting username and hashed password into the db
	_, err = a.Pgconn.Exec(r.Context(), "INSERT INTO users (username,password_hash) VALUES ($1,$2)", Request.Username, hashpassword)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			http.Error(w, "Username already exists", http.StatusConflict)
			return
		}
		http.Error(w, "Database Error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

func (a *App) Login(w http.ResponseWriter, r *http.Request) {
	var Request models.UserRequest
	if !decodeJSON(w, r, &Request) {
		return
	}
	Request.Username = strings.TrimSpace(Request.Username)
	if Request.Username == "" || Request.Password == "" {
		http.Error(w, "username and password are required", http.StatusBadRequest)
		return
	}

	///get the hash pass in db for the username request
	var userid int
	var hashpass string
	err := a.Pgconn.QueryRow(r.Context(), "SELECT password_hash,id FROM users WHERE username = $1", Request.Username).Scan(&hashpass, &userid)
	if err != nil {
		if err == pgx.ErrNoRows {
			http.Error(w, "Invalid username or password", http.StatusUnauthorized)
		} else {
			http.Error(w, "Database error", http.StatusInternalServerError)
		}
		return
	}
	//compare stored hash and the new password request
	err = bcrypt.CompareHashAndPassword([]byte(hashpass), []byte(Request.Password))
	if err != nil {
		http.Error(w, "Invalid username or password", http.StatusUnauthorized)
		return
	}

	//creeate an accesstoken
	tokenstring, err := auth.CreateAcessToken(userid)
	if err != nil {
		http.Error(w, "jwt error", http.StatusServiceUnavailable)
		return
	}

	//creating a token header to put encode it into the w
	tokenheader := auth.Tokenheader{
		Token: tokenstring,
	}

	if err := json.NewEncoder(w).Encode(tokenheader); err != nil {
		log.Printf("write login response: %v", err)
	}
}

func (a *App) GetTotalbid(w http.ResponseWriter, r *http.Request) {
	userid, ok := userID(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	var totalbid int

	err := a.Pgconn.QueryRow(r.Context(), "SELECT totalbid FROM users WHERE id = $1", userid).Scan(&totalbid)
	if err != nil {
		http.Error(w, "Database error", http.StatusInternalServerError)
		return
	}
	if err := json.NewEncoder(w).Encode(map[string]int{"totalbid": totalbid}); err != nil {
		log.Printf("write total bid response: %v", err)
	}
}
