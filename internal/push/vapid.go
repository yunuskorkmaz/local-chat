package push

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	webpush "github.com/SherClockHolmes/webpush-go"
)

// Keys is the server's VAPID key pair. Subscriptions are bound to the public
// key, so it must survive restarts or every phone would have to resubscribe.
type Keys struct {
	Public  string `json:"public"`
	Private string `json:"private"`
}

func LoadOrCreateKeys(dataDir string) (Keys, error) {
	path := filepath.Join(dataDir, "vapid.json")
	raw, err := os.ReadFile(path)
	if err == nil {
		var k Keys
		if err := json.Unmarshal(raw, &k); err != nil {
			return Keys{}, err
		}
		if k.Public == "" || k.Private == "" {
			return Keys{}, errors.New("vapid.json is missing a key")
		}
		return k, nil
	}
	if !os.IsNotExist(err) {
		return Keys{}, err
	}
	private, public, err := webpush.GenerateVAPIDKeys()
	if err != nil {
		return Keys{}, err
	}
	k := Keys{Public: public, Private: private}
	out, err := json.Marshal(k)
	if err != nil {
		return Keys{}, err
	}
	if err := os.WriteFile(path, out, 0o600); err != nil {
		return Keys{}, err
	}
	return k, nil
}
