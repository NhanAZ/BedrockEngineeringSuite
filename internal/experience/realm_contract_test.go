package experience

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/df-mc/go-xsapi/v2/xal"
	"github.com/df-mc/go-xsapi/v2/xal/sisu"
	"github.com/df-mc/go-xsapi/v2/xal/xasd"
	"github.com/df-mc/go-xsapi/v2/xal/xasu"
	"github.com/df-mc/go-xsapi/v2/xal/xsts"
	"github.com/sandertv/gophertunnel/minecraft/auth"
	"github.com/sandertv/gophertunnel/minecraft/realms"
	"golang.org/x/oauth2"
)

type serviceContractTransport func(*http.Request) (*http.Response, error)

func (f serviceContractTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// This tests the bundled client's observed wire contract with synthetic
// credentials and responses. It cannot establish live service authorization.
func TestBundledRealmAddressContract(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		want   error
	}{
		{"address", http.StatusOK, nil},
		{"not a member", http.StatusForbidden, realms.ErrPlayerNotInRealm},
		{"not found", http.StatusNotFound, realms.ErrRealmNotFound},
		{"offline cancellation", http.StatusServiceUnavailable, context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			token := &xsts.Token{
				Token:    "synthetic",
				NotAfter: time.Now().Add(time.Hour),
				DisplayClaims: xsts.DisplayClaims{UserInfo: []xsts.UserInfo{{
					UserInfo: xasu.UserInfo{UserHash: "synthetic"},
				}}},
			}
			src := oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "synthetic"})
			session := (sisu.Config{}).New(src, &sisu.SessionConfig{
				DeviceTokenSource: xasd.ReuseTokenSource(xal.Config{}, nil, nil),
				Snapshot: &sisu.Snapshot{XSTSTokens: map[string]*xsts.Token{
					"https://pocket.realms.minecraft.net/": token,
				}},
			})
			ctx = auth.WithXBLTokenCache(ctx, auth.ReuseTokenCache(session))
			requests := 0
			client := &http.Client{Transport: serviceContractTransport(func(req *http.Request) (*http.Response, error) {
				requests++
				if req.Method != http.MethodGet || req.URL.String() != "https://bedrock.frontendlegacy.realms.minecraft-services.net/worlds/123/join" ||
					req.Header.Get("Authorization") != "XBL3.0 x=synthetic;synthetic" ||
					req.Header.Get("Client-Version") == "" {
					t.Error("unexpected Realm join request")
				}
				if tc.status == http.StatusServiceUnavailable {
					cancel()
				}
				return &http.Response{
					StatusCode: tc.status,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(`{"address":"example.org:19132","networkProtocol":"DEFAULT"}`)),
					Request:    req,
				}, nil
			})}
			address, err := realms.NewClient(src, client).RealmAddress(ctx, 123)
			if !errors.Is(err, tc.want) || requests != 1 {
				t.Fatalf("error = %v, requests = %d, want %v and one request", err, requests, tc.want)
			}
			if tc.want == nil && (address.Address != "example.org:19132" || address.NetworkProtocol != realms.NetworkProtocolDefault) {
				t.Fatalf("unexpected synthetic address: %+v", address)
			}
		})
	}
}
