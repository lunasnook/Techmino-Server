package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"github.com/gorilla/websocket"
)

func TestRoomLifecycleAndPassword(t *testing.T) {
	s:=&server{rooms:map[string]*room{},clients:map[*client]struct{}{}}
	ts:=httptest.NewServer(httpHandler(s)); defer ts.Close()
	u:="ws"+ts.URL[4:]+"/techmino/ws/v1"
	a,_:=websocket.DefaultDialer.Dial(u,nil); defer a.Close(); b,_:=websocket.DefaultDialer.Dial(u,nil); defer b.Close()
	send:=func(w *websocket.Conn,action int,data any){raw,_:=json.Marshal(data);_ = w.WriteJSON(message{Action:action,Data:raw})}
	send(a,roomCreate,map[string]any{"capacity":2,"info":map[string]any{"name":"private"},"password":"pw"}); var got response; _=a.ReadJSON(&got); if got.Errno!=0{t.Fatal(got.Message)}
	created:=got.Data.(map[string]any)
	roomID:=created["roomId"].(string)
	send(b,roomEnter,map[string]any{"roomId":roomID,"password":"bad"});_ = b.ReadJSON(&got);if got.Errno==0{t.Fatal("wrong password accepted")}
	send(b,roomEnter,map[string]any{"roomId":roomID,"password":"pw"});_ = b.ReadJSON(&got);if got.Errno!=0{t.Fatal(got.Message)}
	_ = a.ReadJSON(&got)
	send(a,roomRemove,map[string]any{"roomId":roomID});_ = a.ReadJSON(&got);if got.Errno!=0{t.Fatal(got.Message)}
	if len(s.rooms)!=0{t.Fatal("room was not deleted")}
}

func httpHandler(s *server) http.Handler { mux:=http.NewServeMux();mux.HandleFunc("/techmino/ws/v1",s.websocket);return mux }
