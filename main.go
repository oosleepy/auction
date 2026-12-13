package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"sync"
	"time"

	"auction/config"
	"auction/internal/auth"
	redis "auction/internal/cache"
	"auction/internal/db"
	"auction/internal/handler"
	"github.com/gorilla/websocket"
	"github.com/joho/godotenv"
)

func main() {

	if err := godotenv.Load(); err != nil && !os.IsNotExist(err) {
		log.Printf("load .env: %v", err)
	}
	cfg := config.Loadconfig()
	if err := cfg.Validate(); err != nil {
		log.Fatal(err)
	}
	redisconn, err := redis.Redisconn(cfg.RedisURL)
	if err != nil {
		log.Fatalf("redis connection error: %v", err)
	}
	pgconn, err := db.Pgconn(cfg.PostgresURL)
	if err != nil {
		_ = redisconn.Close()
		log.Fatalf("postgres connection error: %v", err)
	}
	defer redisconn.Close()
	defer pgconn.Close()

	//without make -> creates a nil map which when writing -> panic
	//with make -> underlying mememory is handled -> when writing -> no panic
	cancel := make(map[string]context.CancelFunc)       //create a hashmap [string] = cancelFunc
	m := make(map[string]*sync.Mutex)                   //creates a hashmap [string] = *sync.Mutex
	connectionmap := make(map[string][]*websocket.Conn) //creates hashmap [string] = [*websocket.Con,*websoccekt.con....]
	realtimemutex := make(map[string]*sync.Mutex)       // creates hashmap [string] = *sync.Mutex

	//create a struct with methods which all handler are functions of , yk?
	//we use struct with methods to persist the memory of the redisconn and postgresconn mutexes etc across several handler calls
	//if struct with methods was not used then each time handler is called a separate redis and postgres and mutex is called ykyk
	app := &handler.App{
		Redisconn:     redisconn,
		Pgconn:        pgconn,
		Mutexbid:      m,
		Cancel:        cancel,
		Connectionmap: connectionmap,
		Realtimemutex: realtimemutex,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/setbid", auth.VerifyMiddleware(http.HandlerFunc(app.Setbid)))
	mux.HandleFunc("/bid", auth.VerifyMiddleware(http.HandlerFunc(app.Bid)))
	mux.HandleFunc("/getbid", app.Getbid)
	mux.HandleFunc("/ws", app.Ws)
	mux.HandleFunc("/listactive", app.Listactive)
	mux.HandleFunc("/listhistory", app.Listhistory)
	mux.HandleFunc("/register", app.Register)
	mux.HandleFunc("/login", app.Login)
	mux.HandleFunc("/mybid", auth.VerifyMiddleware(http.HandlerFunc(app.GetTotalbid)))

	fs := http.FileServer(http.Dir("./frontend"))
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		fs.ServeHTTP(w, r)
	}))

	server := &http.Server{Addr: cfg.Addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Printf("server started on %s", cfg.Addr)
	if err := server.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
