package main

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"go.mau.fi/whatsmeow/proto/waAdv"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	waLog "go.mau.fi/whatsmeow/util/log"
)

// linkedManager is a Manager over a fresh store holding one linked number
// under name, saved but not connected. Nothing here touches the network.
func linkedManager(t *testing.T, name string) *Manager {
	t.Helper()
	ctx := context.Background()
	dir := t.TempDir()
	dsn := "file:" + filepath.Join(dir, "store.db") + "?_foreign_keys=on"
	container, err := sqlstore.New(ctx, "sqlite3", dsn, waLog.Noop)
	if err != nil {
		t.Fatal(err)
	}
	m := &Manager{
		container: container,
		log:       waLog.Noop,
		metaPath:  filepath.Join(dir, "sessions.json"),
		clients:   map[string]*Client{},
		names:     map[string]string{},
	}
	d := container.NewDevice()
	d.ID = &types.JID{User: "201001234567", Device: 1, Server: types.DefaultUserServer}
	d.Account = &waAdv.ADVSignedDeviceIdentity{
		Details:             []byte{1},
		AccountSignature:    make([]byte, 64),
		AccountSignatureKey: make([]byte, 32),
		DeviceSignature:     make([]byte, 64),
	}
	if err := container.PutDevice(ctx, d); err != nil {
		t.Fatal(err)
	}
	m.clients[name] = m.newClient(name, d)
	m.names[d.ID.String()] = name
	return m
}

func storedDevices(t *testing.T, m *Manager) int {
	t.Helper()
	devices, err := m.container.GetAllDevices(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return len(devices)
}

// Pressing Link while a linked number is still connecting keeps the link.
func TestLinkKeepsANumberThatIsStillConnecting(t *testing.T) {
	m := linkedManager(t, "main")
	before, _ := m.Get("main")

	c, err := m.Pair(context.Background(), "main")
	if !errors.Is(err, ErrSessionExists) {
		t.Fatalf("Pair = %v, want ErrSessionExists", err)
	}
	if after, ok := m.Get("main"); !ok || after != before || c != before {
		t.Fatal("the linked number was replaced")
	}
	if n := storedDevices(t, m); n != 1 {
		t.Fatalf("%d devices stored, want 1", n)
	}
}

// Unlinking a number that is not connected removes it from the store too, so
// the next start cannot bring it back.
func TestUnlinkedNumberDoesNotComeBackAfterARestart(t *testing.T) {
	m := linkedManager(t, "main")

	if err := m.Logout(context.Background(), "main"); err != nil {
		t.Fatalf("Logout = %v", err)
	}
	if _, ok := m.Get("main"); ok {
		t.Fatal("the session is still listed")
	}
	if n := storedDevices(t, m); n != 0 {
		t.Fatalf("%d devices left in the store, want 0", n)
	}
	if len(m.names) != 0 {
		t.Fatalf("names left: %v", m.names)
	}
}
