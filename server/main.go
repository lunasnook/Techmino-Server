package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

const (
	globalOnlineCount = 1000
	matchFinish        = 1100
	matchStart         = 1102
	playerUpdateConf   = 1200
	playerFinish       = 1201
	playerJoinGroup    = 1202
	playerSetReady     = 1203
	playerSetHost      = 1204
	playerSetState     = 1205
	playerStream       = 1206
	playerSetPlayMode  = 1207
	roomChat           = 1300
	roomCreate         = 1301
	roomGetData        = 1302
	roomSetData        = 1303
	roomGetInfo        = 1304
	roomSetInfo        = 1305
	roomEnter          = 1306
	roomKick           = 1307
	roomLeave          = 1308
	roomFetch          = 1309
	roomSetPassword    = 1310
	roomRemove         = 1311
)

type message struct { Action int `json:"action"`; Data json.RawMessage `json:"data"` }
type response struct { Action int `json:"action"`; Errno int `json:"errno"`; Message string `json:"message,omitempty"`; Data any `json:"data,omitempty"`; Info any `json:"info,omitempty"` }
type info struct { Name string `json:"name"`; Type string `json:"type"`; Version string `json:"version"`; Description string `json:"description,omitempty"` }
type player struct { PlayerID int64 `json:"playerId"`; Group int `json:"group"`; Role string `json:"role"`; Type string `json:"type"`; State string `json:"state"`; Config string `json:"config"`; History string `json:"history,omitempty"` ; conn *client }
type room struct { RoomID string `json:"roomId"`; Info info `json:"info"`; Data map[string]any `json:"data"`; Count map[string]int `json:"count"`; Capacity int `json:"capacity"`; Private bool `json:"private"`; State string `json:"state"`; Seed int64 `json:"seed,omitempty"`; Players []*player `json:"players,omitempty"`; Password string `json:"-"`; Host int64 `json:"-"` }
type client struct { ws *websocket.Conn; uid int64; room *room; write sync.Mutex }
type server struct { mu sync.RWMutex; rooms map[string]*room; clients map[*client]struct{}; nextRoom uint64 }

var upgrader = websocket.Upgrader{ReadBufferSize: 4096, WriteBufferSize: 65536, CheckOrigin: func(*http.Request) bool { return true }}
var online atomic.Int64

func main() {
	s := &server{rooms: map[string]*room{}, clients: map[*client]struct{}{}}
	http.HandleFunc("/techmino/ws/v1", s.websocket)
	http.HandleFunc("/techmino/api/v1/auth/check", authCheck)
	http.HandleFunc("/studio26f/api/v1/auth/check", authCheck)
	http.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK); _, _ = w.Write([]byte("ok\n")) })
	addr := getenv("TECHMINO_ADDR", ":8081")
	log.Printf("Techmino server listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}

func authCheck(w http.ResponseWriter, r *http.Request) {
	token := r.Header.Get("x-access-token")
	if token == "" { http.Error(w, `{"code":401,"message":"missing token"}`, http.StatusUnauthorized); return }
	h := sha256.Sum256([]byte(token)); id := int64(binaryID(h[:]))
	writeJSON(w, map[string]any{"code": 200, "data": map[string]any{"playerId": id, "accessToken": token}})
}

func binaryID(b []byte) uint64 { var n uint64; for _, v := range b[:8] { n = n<<8 | uint64(v) }; return n%900000000 + 100000000 }
func getenv(k, fallback string) string { if v := os.Getenv(k); v != "" { return v }; return fallback }
func hashPassword(p string) string { h := sha256.Sum256([]byte(p)); return hex.EncodeToString(h[:]) }
func decode[T any](raw json.RawMessage, out *T) error { if len(raw)==0 || string(raw)=="null" { return nil }; return json.Unmarshal(raw, out) }
func writeJSON(w http.ResponseWriter, v any) { w.Header().Set("Content-Type", "application/json"); _ = json.NewEncoder(w).Encode(v) }
func (s *server) send(c *client, action int, data any) { c.write.Lock(); defer c.write.Unlock(); _ = c.ws.WriteJSON(response{Action: action, Errno: 0, Data: data}) }
func (s *server) sendInfo(c *client, action int, value info) { c.write.Lock(); defer c.write.Unlock(); _ = c.ws.WriteJSON(response{Action: action, Errno: 0, Info: value}) }
func (s *server) error(c *client, action int, text string) { c.write.Lock(); defer c.write.Unlock(); _ = c.ws.WriteJSON(response{Action: action, Errno: 1, Message: text}) }
func (s *server) broadcast(r *room, action int, data any, except *client) { for _, p := range r.Players { if p.conn != except { s.send(p.conn, action, data) } } }
func publicRoom(r *room) room { x := *r; x.Players=nil; x.Password=""; x.Host=0; return x }
func (s *server) snapshot(r *room) room { x:=*r; x.Players=append([]*player(nil),r.Players...); x.Password=""; x.Host=0; return x }
func (s *server) counts(r *room) { r.Count=map[string]int{"Gamer":0,"Spectator":0}; for _,p:=range r.Players { r.Count[p.Type]++ } }
func (s *server) roomData(r *room) room { s.counts(r); return s.snapshot(r) }
func (s *server) newID() string { s.nextRoom++; return fmt.Sprintf("%d-%d", time.Now().UnixNano(), s.nextRoom) }

func (s *server) websocket(w http.ResponseWriter, r *http.Request) {
	ws, err := upgrader.Upgrade(w,r,nil); if err != nil{return}
	ws.SetReadLimit(1 << 20)
	token:=r.Header.Get("x-access-token"); if token=="" { token=r.RemoteAddr }
	h:=sha256.Sum256([]byte(token)); c:=&client{ws:ws,uid:int64(binaryID(h[:]))}; s.mu.Lock(); s.clients[c]=struct{}{}; s.mu.Unlock(); online.Add(1); defer s.disconnect(c)
	for { var m message; if err:=ws.ReadJSON(&m); err!=nil{return}; s.handle(c,m) }
}
func (s *server) disconnect(c *client) { online.Add(-1); s.mu.Lock(); defer s.mu.Unlock(); delete(s.clients,c); if c.room!=nil { s.leaveLocked(c,true) }; _=c.ws.Close() }
func (s *server) handle(c *client,m message) {
	s.mu.Lock(); defer s.mu.Unlock()
	var err error
	switch m.Action {
	case globalOnlineCount: s.send(c,m.Action,online.Load()); return
	case roomFetch: var d struct{PageIndex int `json:"pageIndex"`; PageSize int `json:"pageSize"`}; _=decode(m.Data,&d); list:=[]room{}; for _,r:=range s.rooms { if !r.Private {s.counts(r);list=append(list,publicRoom(r))} }; s.send(c,m.Action,list); return
	case roomCreate: err=s.createLocked(c,m.Data)
	case roomEnter: err=s.enterLocked(c,m.Data)
	case roomLeave: s.leaveLocked(c,false); return
	case roomRemove: err=s.removeLocked(c,m.Data)
	case roomKick: err=s.kickLocked(c,m.Data)
	case roomSetPassword: err=s.passwordLocked(c,m.Data)
	case roomChat: err=s.chatLocked(c,m.Data)
	case roomGetData,roomSetData,roomGetInfo,roomSetInfo: err=s.roomMetaLocked(c,m.Action,m.Data)
	case playerUpdateConf,playerFinish,playerJoinGroup,playerSetReady,playerSetHost,playerSetState,playerStream,playerSetPlayMode,matchFinish: err=s.playerActionLocked(c,m.Action,m.Data)
	default: err=fmt.Errorf("unknown action %d",m.Action)
	}
	if err!=nil{s.error(c,m.Action,err.Error())}
}
