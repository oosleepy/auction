const DOM = {
    authSection: document.getElementById('auth-section'),
    dashboardSection: document.getElementById('dashboard-section'),
    tabLogin: document.getElementById('tab-login'),
    tabRegister: document.getElementById('tab-register'),
    authForm: document.getElementById('auth-form'),
    authSubmit: document.getElementById('auth-submit'),
    authMsg: document.getElementById('auth-msg'),
    
    userDisplay: document.getElementById('user-display'),
    totalBid: document.getElementById('total-bid'),
    logoutBtn: document.getElementById('logout-btn'),
    
    createAuctionForm: document.getElementById('create-auction-form'),
    createMsg: document.getElementById('create-msg'),
    
    activeList: document.getElementById('active-list'),
    refreshActive: document.getElementById('refresh-active'),
    
    historyList: document.getElementById('history-list'),
    refreshHistory: document.getElementById('refresh-history'),
    
    biddingModal: document.getElementById('bidding-modal'),
    modalAuctionName: document.getElementById('modal-auction-name'),
    modalCurrentBid: document.getElementById('modal-current-bid'),
    modalCountdown: document.getElementById('modal-countdown'),
    placeBidForm: document.getElementById('place-bid-form'),
    newBid: document.getElementById('new-bid'),
    bidMsg: document.getElementById('bid-msg'),
    closeBtn: document.querySelector('.close-btn'),
    authTitle: document.getElementById('auth-title'),
    password: document.getElementById('password')
};

let currentMode = 'login'; // 'login' or 'register'
let currentWs = null;
let activeModalAuction = null;
let activeModalEndsAt = null;
let modalReturnFocus = null;

// Initialize
function init() {
    checkAuth();
    attachListeners();
}

function attachListeners() {
    DOM.tabLogin.addEventListener('click', () => switchAuthMode('login'));
    DOM.tabRegister.addEventListener('click', () => switchAuthMode('register'));
    DOM.authForm.addEventListener('submit', handleAuth);
    DOM.logoutBtn.addEventListener('click', logout);
    DOM.createAuctionForm.addEventListener('submit', handleCreateAuction);
    DOM.refreshActive.addEventListener('click', loadActiveAuctions);
    DOM.refreshHistory.addEventListener('click', loadHistory);
    DOM.closeBtn.addEventListener('click', closeModal);
    DOM.placeBidForm.addEventListener('submit', handlePlaceBid);
    document.querySelector('[data-close-modal]').addEventListener('click', closeModal);
    document.addEventListener('keydown', (event) => {
        if (event.key === 'Escape' && !DOM.biddingModal.classList.contains('hidden')) closeModal();
    });
}

// Authentication
function switchAuthMode(mode) {
    currentMode = mode;
    if (mode === 'login') {
        DOM.tabLogin.classList.add('active');
        DOM.tabRegister.classList.remove('active');
        DOM.tabLogin.setAttribute('aria-selected', 'true');
        DOM.tabRegister.setAttribute('aria-selected', 'false');
        DOM.authTitle.textContent = 'Sign in';
        DOM.authSubmit.textContent = 'Sign in';
        DOM.password.autocomplete = 'current-password';
        DOM.password.removeAttribute('minlength');
    } else {
        DOM.tabRegister.classList.add('active');
        DOM.tabLogin.classList.remove('active');
        DOM.tabRegister.setAttribute('aria-selected', 'true');
        DOM.tabLogin.setAttribute('aria-selected', 'false');
        DOM.authTitle.textContent = 'Create account';
        DOM.authSubmit.textContent = 'Create account';
        DOM.password.autocomplete = 'new-password';
        DOM.password.minLength = 8;
    }
    DOM.authMsg.textContent = '';
}

function checkAuth() {
    const token = localStorage.getItem('token');
    if (token) {
        showDashboard();
        loadActiveAuctions();
        loadHistory();
        loadTotalBid();
    } else {
        showAuth();
    }
}

function showAuth() {
    DOM.authSection.classList.remove('hidden');
    DOM.dashboardSection.classList.add('hidden');
    DOM.biddingModal.classList.add('hidden');
}

function showDashboard() {
    DOM.authSection.classList.add('hidden');
    DOM.dashboardSection.classList.remove('hidden');
    DOM.userDisplay.textContent = localStorage.getItem('username') || 'User';
}

function logout() {
    localStorage.removeItem('token');
    localStorage.removeItem('username');
    if (currentWs) {
        currentWs.close();
        currentWs = null;
    }
    activeModalAuction = null;
    showAuth();
}

async function handleAuth(e) {
    e.preventDefault();
    const username = document.getElementById('username').value;
    const password = document.getElementById('password').value;
    const endpoint = currentMode === 'login' ? '/login' : '/register';
    
    DOM.authMsg.textContent = 'Processing...';
    DOM.authMsg.className = 'msg';
    
    try {
        const res = await fetch(endpoint, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ username, password })
        });
        
        if (res.ok) {
            if (currentMode === 'login') {
                const data = await res.json();
                localStorage.setItem('token', data.token);
                localStorage.setItem('username', username);
                checkAuth();
            } else {
                switchAuthMode('login');
                DOM.authMsg.textContent = 'Account created. Sign in to continue.';
                DOM.authMsg.className = 'msg success';
            }
        } else {
            const err = await res.text();
            DOM.authMsg.textContent = err || 'Authentication failed';
            DOM.authMsg.className = 'msg error';
        }
    } catch (err) {
        DOM.authMsg.textContent = 'Network error';
        DOM.authMsg.className = 'msg error';
    }
}

function getAuthHeaders() {
    return {
        'Content-Type': 'application/json',
        'Authorization': 'Bearer ' + localStorage.getItem('token')
    };
}

// User Info
async function loadTotalBid() {
    try {
        const res = await fetch('/mybid', { headers: getAuthHeaders() });
        if (res.ok) {
            const data = await res.json();
            DOM.totalBid.textContent = data.totalbid || 0;
        }
    } catch (e) {
        console.error("Could not load total bid", e);
    }
}

// Dashboard Actions
async function handleCreateAuction(e) {
    e.preventDefault();
    const name = document.getElementById('auction-name').value;
    const bid = document.getElementById('initial-bid').value;
    const expiry = parseInt(document.getElementById('expiry-time').value);
    
    DOM.createMsg.textContent = 'Creating...';
    DOM.createMsg.className = 'msg';
    
    try {
        const res = await fetch('/setbid', {
            method: 'POST',
            headers: getAuthHeaders(),
            body: JSON.stringify({ name, bid, time: expiry })
        });
        
        if (res.ok) {
            DOM.createMsg.textContent = 'Auction created!';
            DOM.createMsg.className = 'msg success';
            DOM.createAuctionForm.reset();
            loadActiveAuctions();
        } else {
            const err = await res.text();
            DOM.createMsg.textContent = err || 'Failed to create';
            DOM.createMsg.className = 'msg error';
        }
    } catch (err) {
        DOM.createMsg.textContent = 'Network error';
        DOM.createMsg.className = 'msg error';
    }
}

async function loadActiveAuctions() {
    try {
        const res = await fetch('/listactive');
        if (res.ok) {
            const data = await res.json();
            const list = data.active_auciton || []; // Matches JSON tag in Go struct
            
            DOM.activeList.innerHTML = '';
            if (list.length === 0) {
                showEmpty(DOM.activeList, 'No active auctions. Create one to get started.');
                return;
            }
            
            for (const name of list) {
                // Fetch current bid for each to display
                const bidRes = await fetch('/getbid', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ name })
                });
                
                let currentBid = '?';
                let endsAt = null;
                if (bidRes.ok) {
                    const bidData = await bidRes.json();
                    currentBid = bidData.bid;
                    const parsedEndsAt = Number(bidData.ends_at);
                    if (Number.isFinite(parsedEndsAt) && parsedEndsAt > 0) endsAt = parsedEndsAt;
                }
                
                const li = document.createElement('li');
                const info = document.createElement('div');
                info.className = 'item-info';
                const title = document.createElement('h3');
                title.textContent = name;
                const bid = document.createElement('p');
                bid.append('Current bid · ');
                const amount = document.createElement('strong');
                amount.textContent = currentBid;
                bid.append(amount);
                info.append(title, bid);
                const countdown = document.createElement('p');
                countdown.className = 'auction-countdown';
                countdown.textContent = endsAt ? '…' : '—';
                if (endsAt) countdown.dataset.endsAt = String(endsAt);
                const countdownCaption = document.createElement('span');
                countdownCaption.textContent = 'Time remaining · ';
                countdown.prepend(countdownCaption);
                info.append(countdown);
                const action = document.createElement('div');
                action.className = 'item-action';
                const join = document.createElement('button');
                join.className = 'button';
                join.type = 'button';
                join.textContent = 'Join';
                join.addEventListener('click', () => openModal(name, currentBid, endsAt));
                action.append(join);
                li.append(info, action);
                DOM.activeList.appendChild(li);
            }
        } else {
            DOM.activeList.replaceChildren();
            showEmpty(DOM.activeList, 'Could not load active auctions. Try again.');
        }
    } catch (e) {
        console.error(e);
        DOM.activeList.replaceChildren();
        showEmpty(DOM.activeList, 'Could not load active auctions. Try again.');
    }
}

async function loadHistory() {
    try {
        const res = await fetch('/listhistory');
        if (res.ok) {
            const data = await res.json();
            DOM.historyList.innerHTML = '';
            if (!data || data.length === 0) {
                showEmpty(DOM.historyList, 'No completed auctions yet.');
                return;
            }
            
            data.forEach(item => {
                const date = new Date(item.created_at).toLocaleString();
                const li = document.createElement('li');
                const info = document.createElement('div');
                info.className = 'item-info';
                const title = document.createElement('h4');
                title.textContent = item.bid_name;
                const detail = document.createElement('p');
                detail.append(`Winner ${item.userid} · `);
                const amount = document.createElement('strong');
                amount.textContent = item.bid_amt;
                detail.append(amount);
                const timestamp = document.createElement('p');
                timestamp.textContent = date;
                info.append(title, detail, timestamp);
                li.append(info);
                DOM.historyList.appendChild(li);
            });
        } else {
            DOM.historyList.replaceChildren();
            showEmpty(DOM.historyList, 'Could not load auction history. Try again.');
        }
    } catch (e) {
        console.error(e);
        DOM.historyList.replaceChildren();
        showEmpty(DOM.historyList, 'Could not load auction history. Try again.');
    }
}

function showEmpty(list, message) {
    const item = document.createElement('li');
    item.className = 'empty-state';
    item.textContent = message;
    list.append(item);
}

// Bidding Modal and WS
function openModal(name, initialBid, endsAt) {
    modalReturnFocus = document.activeElement;
    activeModalAuction = name;
    activeModalEndsAt = endsAt || null;
    DOM.modalAuctionName.textContent = name;
    DOM.modalCurrentBid.textContent = initialBid;
    DOM.bidMsg.textContent = '';
    DOM.newBid.value = '';
    DOM.biddingModal.classList.remove('hidden');
    updateCountdowns();
    DOM.newBid.focus();
    connectWS(name);
}

function closeModal() {
    DOM.biddingModal.classList.add('hidden');
    if (currentWs) {
        currentWs.close();
        currentWs = null;
    }
    activeModalAuction = null;
    activeModalEndsAt = null;
    DOM.bidMsg.textContent = '';
    if (modalReturnFocus && modalReturnFocus.isConnected) modalReturnFocus.focus();
    modalReturnFocus = null;
}

function formatCountdown(endsAt) {
    if (!Number.isFinite(endsAt) || endsAt <= 0) return '—';
    const secondsLeft = Math.ceil((endsAt - Date.now()) / 1000);
    if (secondsLeft <= 0) return 'Ended';
    const days = Math.floor(secondsLeft / 86400);
    const hours = Math.floor((secondsLeft % 86400) / 3600);
    const minutes = Math.floor((secondsLeft % 3600) / 60);
    const seconds = secondsLeft % 60;
    if (days > 0) return `${days}d ${String(hours).padStart(2, '0')}h`;
    if (hours > 0) return `${hours}:${String(minutes).padStart(2, '0')}:${String(seconds).padStart(2, '0')}`;
    return `${String(minutes).padStart(2, '0')}:${String(seconds).padStart(2, '0')}`;
}

function updateCountdowns() {
    document.querySelectorAll('.auction-countdown[data-ends-at]').forEach((label) => {
        const endsAt = Number(label.dataset.endsAt);
        const ended = endsAt <= Date.now();
        label.lastChild.textContent = ` ${formatCountdown(endsAt)}`;
        if (!ended) return;
        const row = label.closest('li');
        const join = row?.querySelector('.item-action button');
        if (join) {
            join.disabled = true;
            join.textContent = 'Ended';
        }
        if (row && !row.dataset.refreshScheduled) {
            row.dataset.refreshScheduled = 'true';
            setTimeout(loadActiveAuctions, 1200);
        }
    });

    if (activeModalEndsAt) {
        const ended = activeModalEndsAt <= Date.now();
        DOM.modalCountdown.textContent = formatCountdown(activeModalEndsAt);
        DOM.placeBidForm.querySelector('button[type="submit"]').disabled = ended;
    } else {
        DOM.modalCountdown.textContent = '—';
        DOM.placeBidForm.querySelector('button[type="submit"]').disabled = false;
    }
}

function connectWS(name) {
    if (currentWs) currentWs.close();
    
    const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
    const params = new URLSearchParams({ name });
    const wsUrl = `${protocol}//${window.location.host}/ws?${params.toString()}`;
    
    currentWs = new WebSocket(wsUrl);
    
    const socket = currentWs;
    currentWs.onmessage = (event) => {
        let data;
        try { data = JSON.parse(event.data); } catch { return; }
        if (socket !== currentWs) return;
        if (data.name === activeModalAuction) {
            DOM.modalCurrentBid.textContent = data.bid;
            // Add a little pop effect
            DOM.modalCurrentBid.style.transform = 'scale(1.04)';
            setTimeout(() => { DOM.modalCurrentBid.style.transform = 'scale(1)'; }, 180);
        }
    };
    
    currentWs.onerror = (error) => {
        console.error("WS Error:", error);
    };
}

async function handlePlaceBid(e) {
    e.preventDefault();
    if (!activeModalAuction) return;
    
    const bidVal = DOM.newBid.value;
    DOM.bidMsg.textContent = 'Placing...';
    DOM.bidMsg.className = 'msg';
    
    try {
        const res = await fetch('/bid', {
            method: 'POST',
            headers: getAuthHeaders(),
            body: JSON.stringify({ name: activeModalAuction, bid: bidVal })
        });
        
        if (res.status === 202) {
            DOM.bidMsg.textContent = 'Bid accepted!';
            DOM.bidMsg.className = 'msg success';
            DOM.newBid.value = '';
            loadTotalBid();
        } else if (res.status === 409) {
            DOM.bidMsg.textContent = 'Bid too low';
            DOM.bidMsg.className = 'msg error';
        } else if (res.status === 410) {
            DOM.bidMsg.textContent = 'This auction has ended';
            DOM.bidMsg.className = 'msg error';
        } else {
            DOM.bidMsg.textContent = 'Failed to place bid';
            DOM.bidMsg.className = 'msg error';
        }
    } catch (err) {
        DOM.bidMsg.textContent = 'Network error';
        DOM.bidMsg.className = 'msg error';
    }
}

// Ensure smooth transitions
DOM.modalCurrentBid.style.transition = 'transform 0.2s cubic-bezier(0.175, 0.885, 0.32, 1.275)';
setInterval(updateCountdowns, 1000);

init();
