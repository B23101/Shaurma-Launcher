package custompack

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

type cfCatalogTransport func(*http.Request) (*http.Response, error)

func (f cfCatalogTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestCatalogCurseForgeFileAndPluginLink(t *testing.T) {
	oldBase := curseForgeAPIBase
	curseForgeAPIBase = "https://catalog.example"
	t.Cleanup(func() { curseForgeAPIBase = oldBase })
	client := &CurseForgeClient{client: &http.Client{Transport: cfCatalogTransport(func(r *http.Request) (*http.Response, error) {
		var body string
		switch r.URL.Path {
		case "/mods/search":
			if q := r.URL.Query(); q.Get("slug") != "test-plugin" || q.Get("classId") != "5" {
				t.Errorf("unexpected query: %s", r.URL.RawQuery)
			}
			body = `{"data":[{"id":321,"classId":5,"slug":"test-plugin"}]}`
		case "/mods/321/files/12":
			body = `{"data":{"id":12,"modId":321,"displayName":"Test 1.0","fileName":"test.jar","fileLength":2048,"downloadCount":15,"dependencies":[{"modId":654,"relationType":3}]}}`
		case "/mods/321/files/12/changelog":
			body = `{"data":"<p>Release notes</p>"}`
		default:
			t.Fatalf("unexpected request %s", r.URL)
			return nil, nil
		}
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}}
	id, err := client.ResolveCatalogSlug("plugin", "test-plugin")
	if err != nil || id != 321 {
		t.Fatalf("id = %d, err = %v", id, err)
	}
	file, err := client.GetCatalogFile(321, 12)
	if err != nil || file.FileLength != 2048 || file.Downloads != 15 || len(file.Dependencies) != 1 || file.Dependencies[0].RelationType != 3 {
		t.Fatalf("file = %#v, err = %v", file, err)
	}
	changelog, err := client.GetFileChangelog(321, 12)
	if err != nil || changelog != "<p>Release notes</p>" {
		t.Fatalf("changelog = %q, err = %v", changelog, err)
	}
	if cfSortField("downloads") != 6 || cfSortField("newest") != 11 {
		t.Fatal("incorrect CurseForge sort fields")
	}
}

func TestCatalogCurseForgeMultipleGameVersionsAndLoaders(t *testing.T) {
	oldBase := curseForgeAPIBase
	curseForgeAPIBase = "https://catalog.example"
	t.Cleanup(func() { curseForgeAPIBase = oldBase })
	client := &CurseForgeClient{client: &http.Client{Transport: cfCatalogTransport(func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		if q.Get("gameVersions") != `["1.20.1","1.21.1"]` || q.Get("modLoaderTypes") != "[Forge,Fabric]" ||
			q.Get("pageSize") != "20" || q.Get("index") != "20" || q.Has("gameVersion") || q.Has("modLoaderType") {
			t.Errorf("unexpected query: %s", r.URL.RawQuery)
		}
		body := `{"data":[{"id":321,"classId":6,"slug":"test-mod"}],"pagination":{"totalCount":21}}`
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}}
	entries, total, err := client.SearchProjectsPage("test-multi", "mod", "1.20.1,1.21.1", "forge,fabric", "downloads", 20, 20, nil)
	if err != nil || total != 21 || len(entries) != 1 || entries[0].ID != 321 {
		t.Fatalf("entries = %#v, total = %d, err = %v", entries, total, err)
	}
}
