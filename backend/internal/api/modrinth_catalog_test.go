package api

import (
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

type catalogTransport func(*http.Request) (*http.Response, error)

func (f catalogTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func catalogResponse(body string) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestCatalogVersionSummaryAndDetail(t *testing.T) {
	client := &ModrinthClient{baseURL: "https://catalog.example/v2", client: &http.Client{Transport: catalogTransport(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/v3/project/project123/version":
			if r.URL.Query().Get("include_changelog") != "false" {
				t.Errorf("version summary query: %s", r.URL.RawQuery)
			}
			if r.URL.Query().Get("loader_fields") != `{"game_versions":["1.21.1"]}` {
				t.Errorf("version filter query: %s", r.URL.RawQuery)
			}
			return catalogResponse(`[{"id":"version123","name":"Test Version","project_id":"project123","downloads":12,"environment":"client_only","game_versions":["1.21.1"],"loaders":["mrpack"],"mrpack_loaders":["fabric"]}]`)
		case "/v3/project/project123/version/1.0":
			return catalogResponse(`{"id":"version123","project_id":"project123","name":"Test Version","changelog":"Fixed it","downloads":12,"environment":"client_only","files":[{"filename":"test.jar","size":2048,"primary":true}],"dependencies":[{"project_id":"dependency123","dependency_type":"required"}]}`)
		default:
			t.Fatalf("unexpected request %s", r.URL)
			return nil, nil
		}
	})}}
	versions, err := client.GetProjectVersionSummaries("project123", "1.21.1", "fabric")
	if err != nil || len(versions) != 1 || versions[0].Downloads != 12 || versions[0].Environment != "client_only" ||
		!reflect.DeepEqual(versions[0].Loaders, []string{"fabric"}) {
		t.Fatalf("versions = %#v, err = %v", versions, err)
	}
	v, err := client.GetProjectVersionFull("project123", "1.0")
	if err != nil || v.ID != "version123" || v.Changelog != "Fixed it" || v.Environment != "client_only" ||
		len(v.Files) != 1 || v.Files[0].Size != 2048 || !v.Files[0].Primary ||
		len(v.Dependencies) != 1 || v.Dependencies[0].ProjectID != "dependency123" {
		t.Fatalf("version = %#v, err = %v", v, err)
	}
}

func TestCatalogProjectDisclosures(t *testing.T) {
	client := &ModrinthClient{baseURL: "https://catalog.example/v2", client: &http.Client{Transport: catalogTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/v3/project/example/disclosures" {
			t.Fatalf("unexpected request %s", r.URL)
		}
		return catalogResponse(`{"disclosures":[{"type":"ai_content","uses":["code"],"note":"Used for the renderer","deleted_at":null},{"type":"telemetry","consent":"opt_in","data_collected":["Game version"]},{"type":"archived","deleted_at":"2026-11-24T00:00:00Z"}]}`)
	})}}
	disclosures, err := client.GetProjectDisclosures("example")
	if err != nil || len(disclosures) != 2 {
		t.Fatalf("disclosures = %#v, err = %v", disclosures, err)
	}
	if disclosures[0].Type != "ai_content" || disclosures[0].Note != "Used for the renderer" ||
		!reflect.DeepEqual(disclosures[0].Uses, []string{"code"}) {
		t.Errorf("AI disclosure = %+v", disclosures[0])
	}
	if disclosures[1].Consent != "opt_in" || !reflect.DeepEqual(disclosures[1].DataCollected, []string{"Game version"}) {
		t.Errorf("telemetry disclosure = %+v", disclosures[1])
	}
}

func TestCatalogAdvancedSearch(t *testing.T) {
	client := &ModrinthClient{baseURL: "https://catalog.example/v2", client: &http.Client{Transport: catalogTransport(func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		if r.URL.Path != "/v3/search" {
			t.Fatalf("unexpected request %s", r.URL)
		}
		filters := q.Get("new_filters")
		for _, want := range []string{`project_types = "modpack"`, `compatible_dependency_project_ids = "dependency123" AND compatible_dependency_project_ids = "dependency456"`, `categories != "magic"`, `disclosure_types = "ai_content"`} {
			if !strings.Contains(filters, want) {
				t.Errorf("missing %q in %q", want, filters)
			}
		}
		return catalogResponse(`{"hits":[{"project_id":"pack123","slug":"test-pack","name":"Test Pack","summary":"Description","game_versions":["1.21.1"]}],"total_hits":1}`)
	})}}
	entries, total, err := client.SearchBrowser(BrowserSearchParams{
		Query: "test dependency catalog", ProjectType: "modpack",
		Advanced: BrowserAdvancedFilters{
			Dependencies:       []BrowserDependencyFilter{{ID: "dependency123"}, {ID: "dependency456"}},
			ExcludedCategories: []string{"magic"}, IncludedDisclosures: []string{"ai_content"},
		},
	})
	if err != nil || total != 1 || len(entries) != 1 || entries[0].Type != "modpack" || entries[0].MCVersion != "1.21.1" || entries[0].Name != "Test Pack" {
		t.Fatalf("entries = %#v, total = %d, err = %v", entries, total, err)
	}
}

func TestCatalogShaderLoadersAndGameVersions(t *testing.T) {
	client := &ModrinthClient{baseURL: "https://catalog.example/v2", client: &http.Client{Transport: catalogTransport(func(r *http.Request) (*http.Response, error) {
		var facets [][]string
		err := json.Unmarshal([]byte(r.URL.Query().Get("facets")), &facets)
		want := [][]string{{"project_type:shader"}, {"versions:1.20.1", "versions:1.21.1"}, {"categories:iris", "categories:optifine"},
			{"categories:realistic"}, {"categories!=canvas"}, {"project_id!=installed"}}
		if r.URL.Path != "/v2/search" || err != nil || !reflect.DeepEqual(facets, want) {
			t.Errorf("request %s, facets = %v, err = %v", r.URL, facets, err)
		}
		return catalogResponse(`{"hits":[],"total_hits":0}`)
	})}}
	_, _, err := client.SearchBrowser(BrowserSearchParams{
		Query: "test shader filters", ProjectType: "shader", GameVersion: "1.20.1,1.21.1", Loader: "iris,optifine",
		Advanced: BrowserAdvancedFilters{CategoryGroups: [][]string{{"realistic"}}, ExcludedLoaders: []string{"canvas"}, ExcludedProjects: []string{"installed"}},
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestCatalogIncludesAndExcludesDisclosures(t *testing.T) {
	client := &ModrinthClient{baseURL: "https://catalog.example/v2", client: &http.Client{Transport: catalogTransport(func(r *http.Request) (*http.Response, error) {
		var facets [][]string
		err := json.Unmarshal([]byte(r.URL.Query().Get("facets")), &facets)
		want := [][]string{{"project_type:mod"}, {"disclosure_types:ai_content_code"}, {"disclosure_types!=advertisements"}}
		if r.URL.Path != "/v2/search" || err != nil || !reflect.DeepEqual(facets, want) {
			t.Errorf("request %s, facets = %v, err = %v", r.URL, facets, err)
		}
		return catalogResponse(`{"hits":[],"total_hits":0}`)
	})}}
	_, _, err := client.SearchBrowser(BrowserSearchParams{
		Query: "test catalog disclosures", ProjectType: "mod",
		Advanced: BrowserAdvancedFilters{
			IncludedDisclosures: []string{"ai_content_code"},
			ExcludedDisclosures: []string{"advertisements"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
}
