package derspiegel

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLoginKeycloak(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><head><title>Anmelden</title></head><body><form id="kc-form-login" method="post" action="/username"><input name="username"><button name="login" type="submit">Weiter</button></form></body></html>`)
	})
	mux.HandleFunc("/username", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.FormValue("username") != "reader@example.com" {
			http.Error(w, "unexpected username submission", http.StatusBadRequest)
			return
		}
		fmt.Fprint(w, `<html><head><title>Anmelden</title></head><body><form id="kc-form-login" method="post" action="/password"><input name="password" type="password"><button name="login" type="submit">Anmelden</button></form></body></html>`)
	})
	mux.HandleFunc("/password", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.FormValue("password") != "test-password" {
			http.Error(w, "unexpected password submission", http.StatusBadRequest)
			return
		}
		fmt.Fprint(w, `<html><head><title>Magazine</title></head><body>Logged in</body></html>`)
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	d := New("reader@example.com", "test-password")
	brow := d.browser()
	require.NoError(t, brow.Open(server.URL))
	require.NoError(t, d.login(brow))
	require.Equal(t, "Magazine", brow.Title())
}
