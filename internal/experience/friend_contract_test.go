package experience

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/df-mc/go-xsapi/v2/mpsd"
	"github.com/df-mc/go-xsapi/v2/rta"
	"github.com/df-mc/go-xsapi/v2/xal/xsts"
	"github.com/google/uuid"
)

func TestFriendSessionDirectoryContract(t *testing.T) {
	const handle = "22222222-2222-2222-2222-222222222222"
	const scid = "11111111-1111-1111-1111-111111111111"
	for _, status := range []int{http.StatusOK, http.StatusForbidden} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			requests := 0
			client := &http.Client{Transport: serviceContractTransport(func(req *http.Request) (*http.Response, error) {
				requests++
				if req.Method != http.MethodPost || req.URL.Path != "/handles/query" ||
					req.Header.Get("x-xbl-contract-version") != "107" {
					t.Error("unexpected activity request")
				}
				var body struct {
					SCID   string `json:"scid"`
					Owners struct {
						XUIDs  []string        `json:"xuids"`
						People json.RawMessage `json:"people"`
					} `json:"owners"`
				}
				if err := json.NewDecoder(req.Body).Decode(&body); err != nil ||
					body.SCID != scid || len(body.Owners.XUIDs) != 1 ||
					body.Owners.XUIDs[0] != "123" || body.Owners.People != nil {
					t.Error("activity query must name only the explicitly selected user")
				}
				return &http.Response{
					StatusCode: status, Header: make(http.Header), Request: req,
					Body: io.NopCloser(strings.NewReader(`{"results":[{"id":"` + handle + `","ownerXuid":"123"}]}`)),
				}, nil
			})}
			directory := mpsd.New(client, nil, xsts.UserInfo{XUID: "456"}, nil)
			defer func() {
				if err := directory.Close(); err != nil {
					t.Errorf("close directory: %v", err)
				}
			}()
			results, err := directory.ActivitiesForUsers(context.Background(), uuid.MustParse(scid), []string{"123"})
			if status == http.StatusForbidden {
				if err == nil {
					t.Fatal("authorization failure was accepted")
				}
			} else if err != nil || len(results) != 1 || results[0].ID.String() != handle {
				t.Fatalf("unexpected activity result: %v", err)
			}
			// Membership changes require an RTA subscription. A lookup alone
			// cannot establish a joined session or a Bedrock transport.
			if _, err := directory.Join(context.Background(), uuid.MustParse(handle), mpsd.JoinConfig{}); !errors.Is(err, rta.ErrUnavailable) {
				t.Fatalf("join without RTA = %v", err)
			}
			if requests != 1 {
				t.Fatalf("unexpected request count: %d", requests)
			}
		})
	}
}
