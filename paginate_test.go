package starr_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golift.io/starr"
	"golift.io/starr/lidarr"
	"golift.io/starr/radarr"
	"golift.io/starr/readarr"
	"golift.io/starr/sonarr"
)

// pagedServer pages like the starr apps do: offset = (page-1) * pageSize.
// Records have sequential IDs, beginning with 1.
func pagedServer(t *testing.T, total int) *starr.Config {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
		page, err := strconv.Atoi(req.URL.Query().Get("page"))
		assert.NoError(t, err)

		size, err := strconv.Atoi(req.URL.Query().Get("pageSize"))
		assert.NoError(t, err)

		records := []map[string]int{}
		for id := (page-1)*size + 1; id <= min(page*size, total); id++ {
			records = append(records, map[string]int{"id": id})
		}

		assert.NoError(t, json.NewEncoder(writer).Encode(map[string]any{
			"page": page, "pageSize": size, "totalRecords": total, "records": records,
		}))
	}))
	t.Cleanup(server.Close)

	return starr.New("mockAPIkey", server.URL, 0)
}

// pagedMethod is any method that combines multiple pages into one list.
type pagedMethod func(config *starr.Config, records, perPage int) (any, error)

// pagedMethods is all of them. The blocklist methods have no perPage input.
func pagedMethods() map[string]pagedMethod {
	return map[string]pagedMethod{
		"lidarr.GetQueue": func(config *starr.Config, records, perPage int) (any, error) {
			return lidarr.New(config).GetQueue(records, perPage)
		},
		"lidarr.GetHistory": func(config *starr.Config, records, perPage int) (any, error) {
			return lidarr.New(config).GetHistory(records, perPage)
		},
		"lidarr.GetBlockList": func(config *starr.Config, records, _ int) (any, error) {
			return lidarr.New(config).GetBlockList(records)
		},
		"radarr.GetQueue": func(config *starr.Config, records, perPage int) (any, error) {
			return radarr.New(config).GetQueue(records, perPage)
		},
		"radarr.GetHistory": func(config *starr.Config, records, perPage int) (any, error) {
			return radarr.New(config).GetHistory(records, perPage)
		},
		"radarr.GetBlockList": func(config *starr.Config, records, _ int) (any, error) {
			return radarr.New(config).GetBlockList(records)
		},
		"readarr.GetQueue": func(config *starr.Config, records, perPage int) (any, error) {
			return readarr.New(config).GetQueue(records, perPage)
		},
		"readarr.GetHistory": func(config *starr.Config, records, perPage int) (any, error) {
			return readarr.New(config).GetHistory(records, perPage)
		},
		"readarr.GetBlockList": func(config *starr.Config, records, _ int) (any, error) {
			return readarr.New(config).GetBlockList(records)
		},
		"sonarr.GetQueue": func(config *starr.Config, records, perPage int) (any, error) {
			return sonarr.New(config).GetQueue(records, perPage)
		},
		"sonarr.GetHistory": func(config *starr.Config, records, perPage int) (any, error) {
			return sonarr.New(config).GetHistory(records, perPage)
		},
		"sonarr.GetBlockList": func(config *starr.Config, records, _ int) (any, error) {
			return sonarr.New(config).GetBlockList(records)
		},
	}
}

// pagedList has the fields we check, and they are the same in every app's list.
type pagedList struct {
	TotalRecords int `json:"totalRecords"`
	Records      []struct {
		ID int `json:"id"`
	} `json:"records"`
}

// TestPagedRecords makes sure every record is returned exactly once.
// https://github.com/golift/starr/issues/223
func TestPagedRecords(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		total   int // records in the app.
		records int // records requested.
		perPage int
		expect  int // records returned.
	}{
		{name: "empty", total: 0, records: 0, perPage: 500, expect: 0},
		{name: "one full page", total: 500, records: 2000, perPage: 1, expect: 500},
		{name: "one extra record", total: 501, records: 2000, perPage: 1, expect: 501},
		{name: "short last page", total: 555, records: 0, perPage: 500, expect: 555},
		{name: "one record missing", total: 999, records: 2000, perPage: 1, expect: 999},
		{name: "two full pages", total: 1000, records: 2000, perPage: 1, expect: 1000},
		{name: "three pages", total: 1200, records: 2000, perPage: 1, expect: 1200},
		{name: "fewer than total", total: 2000, records: 600, perPage: 500, expect: 600},
		{name: "fewer than a page", total: 2000, records: 7, perPage: 500, expect: 7},
		{name: "small pages", total: 25, records: 17, perPage: 5, expect: 17},
	}

	for name, method := range pagedMethods() {
		for _, test := range tests {
			t.Run(name+"/"+test.name, func(t *testing.T) {
				t.Parallel()

				output, err := method(pagedServer(t, test.total), test.records, test.perPage)
				require.NoError(t, err)

				body, err := json.Marshal(output)
				require.NoError(t, err)

				var list pagedList
				require.NoError(t, json.Unmarshal(body, &list))
				assert.Equal(t, test.total, list.TotalRecords, "the total must be the count in the app")
				require.Len(t, list.Records, test.expect)

				for idx, record := range list.Records {
					require.Equal(t, idx+1, record.ID, "a record was skipped, repeated or out of order")
				}
			})
		}
	}
}

func TestLimitRecords(t *testing.T) {
	t.Parallel()

	list := []int{1, 2, 3}

	assert.Equal(t, []int{1, 2}, starr.LimitRecords(list, 2))
	assert.Equal(t, list, starr.LimitRecords(list, 3))
	assert.Equal(t, list, starr.LimitRecords(list, 4))
	assert.Equal(t, list, starr.LimitRecords(list, 0), "zero means all records")
	assert.Empty(t, starr.LimitRecords([]int{}, 2))
}
