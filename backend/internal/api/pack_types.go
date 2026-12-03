package api

type PackIndexEntry struct {
	ID                 string   `json:"id"`
	Name               string   `json:"name"`
	Description        string   `json:"description"`
	MCVersion          string   `json:"mc_version"`
	LoaderType         string   `json:"loader_type"`
	LoaderVersion      string   `json:"loader_version"`
	IconURL            string   `json:"icon_url"`
	BackgroundURL      string   `json:"background_url,omitempty"`
	MrpackURL          string   `json:"mrpack_url,omitempty"`
	UpdatedAt          string   `json:"updated_at"`
	Tags               []string `json:"tags,omitempty"`
	Color              string   `json:"color,omitempty"`
	Version            string   `json:"version,omitempty"`
	ServerIP           string   `json:"server_ip,omitempty"`
	OfficialServerSync bool     `json:"official_server_sync,omitempty"`
	ManifestPath       string   `json:"manifest_path,omitempty"`
	LaunchArgs         []string `json:"launch_args,omitempty"`
	RecommendedRAMMB   int      `json:"recommended_ram_mb,omitempty"`
	FolderID           string   `json:"folder_id,omitempty"`
	FolderName         string   `json:"folder_name,omitempty"`
	FolderColor        string   `json:"folder_color,omitempty"`
	FolderOrder        int      `json:"folder_order,omitempty"`
	FolderPosition     int      `json:"folder_position,omitempty"`
}

type PackManifest struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version struct {
		ID             string `json:"id"`
		Name           string `json:"name"`
		Type           string `json:"type"`
		TargetGameInfo struct {
			Version string   `json:"version"`
			Loaders []string `json:"loaders"`
		} `json:"targetGameInfo"`
	} `json:"version"`
	Files []struct {
		Path   string `json:"path"`
		Hashes struct {
			Sha1 string `json:"sha1"`
		} `json:"hashes"`
		Downloads []string `json:"downloads"`
		FileSize  int64    `json:"fileSize"`
	} `json:"files"`
	Dependencies struct {
		Minecraft    string `json:"minecraft"`
		Forge        string `json:"forge,omitempty"`
		FabricLoader string `json:"fabric-loader,omitempty"`
		QuiltLoader  string `json:"quilt-loader,omitempty"`
	} `json:"dependencies"`
}
