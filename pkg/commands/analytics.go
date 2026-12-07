package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type InstallCounts map[string]uint64

func ReadInstallCounts(ctx context.Context) InstallCounts {
	result := make(InstallCounts)
	var mu sync.Mutex
	var group sync.WaitGroup
	client := &http.Client{Timeout: 12 * time.Second}
	for _, item := range []struct{ kind, category string }{{Formula, "install"}, {Cask, "cask-install"}} {
		group.Go(func() {
			url := "https://formulae.brew.sh/api/analytics/" + item.category + "/30d.json"
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
			if err != nil {
				return
			}
			resp, err := client.Do(req)
			if err != nil {
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				return
			}
			var data struct {
				Items []struct {
					Formula string
					Cask    string
					Count   string
				}
			}
			if json.NewDecoder(resp.Body).Decode(&data) != nil {
				return
			}
			counts := make(InstallCounts)
			for _, row := range data.Items {
				name := row.Formula
				if item.kind == Cask {
					name = row.Cask
				}
				if !ValidIdentifier(name, 1) {
					continue
				}
				count, err := strconv.ParseUint(strings.ReplaceAll(row.Count, ",", ""), 10, 64)
				if err == nil {
					counts[item.kind+"/"+name] = count
				}
			}
			mu.Lock()
			for name, count := range counts {
				result[name] = count
			}
			mu.Unlock()
		})
	}
	group.Wait()
	return result
}

func FormatInstallCount(count uint64) string {
	s := strconv.FormatUint(count, 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return fmt.Sprintf("%s installs (30 days)", s)
}
