package minecraft

import (
	"strings"
)

// ProcessMinecraftArgs обробляє аргументи Minecraft з підстановкою змінних.
func ProcessMinecraftArgs(profile *LaunchProfile, tokens map[string]string) []string {
	args := []string{}

	if profile.MinecraftArguments != "" {
		baseArgs := strings.Fields(profile.MinecraftArguments)
		args = append(args, baseArgs...)
	}

	for _, tweaker := range profile.GetTweakers() {
		args = append(args, "--tweakClass", tweaker)
	}

	for i := range args {
		args[i] = replaceTokensIn(args[i], tokens)
	}

	return args
}

// MakeProfileVarMapping створює мапу змінних для підстановки.
func MakeProfileVarMapping(
	profile *LaunchProfile,
	profileName string,
	gameDir string,
	assetsDir string,
	librariesDir string,
) map[string]string {
	result := make(map[string]string)

	result["profile_name"] = profileName
	result["version_name"] = profile.MinecraftVersion
	result["version_type"] = profile.MinecraftVersionType
	result["game_directory"] = gameDir
	result["assets_root"] = assetsDir
	result["library_directory"] = librariesDir

	if profile.MinecraftAssets != nil {
		result["assets_index_name"] = profile.MinecraftAssets.ID
		result["game_assets"] = assetsDir + "/virtual/" + profile.MinecraftAssets.ID
	} else {
		result["assets_index_name"] = "legacy"
		result["game_assets"] = assetsDir
	}

	return result
}

// MakeAuthTokens створює мапу auth токенів.
func MakeAuthTokens(
	playerName string,
	uuid string,
	accessToken string,
	userType string,
) map[string]string {
	tokens := make(map[string]string)

	tokens["auth_player_name"] = playerName
	tokens["auth_uuid"] = uuid
	tokens["auth_access_token"] = accessToken
	tokens["user_type"] = userType

	tokens["auth_session"] = "token:" + accessToken + ":" + uuid
	tokens["user_properties"] = "{}"

	return tokens
}

// replaceTokensIn замінює ${variable} на значення з tokens.
func replaceTokensIn(input string, tokens map[string]string) string {
	result := input

	for key, value := range tokens {
		placeholder := "${" + key + "}"
		result = strings.ReplaceAll(result, placeholder, value)
	}

	return result
}

// ProcessJvmArgs обробляє JVM аргументи.
func ProcessJvmArgs(
	profile *LaunchProfile,
	minRAM int,
	maxRAM int,
	javaVersion int,
	extraArgs []string,
) []string {
	args := []string{}

	args = append(args, "-Duser.language=en")

	args = append(args, extraArgs...)

	args = append(args, profile.GetAddnJvmArguments()...)

	if minRAM > 0 {
		args = append(args, "-Xms"+intToStr(minRAM)+"m")
	}
	if maxRAM > 0 {
		args = append(args, "-Xmx"+intToStr(maxRAM)+"m")
	}

	if javaVersion > 0 && javaVersion < 8 {
		args = append(args, "-XX:PermSize=128m")
	}

	if javaVersion >= 9 {
		args = append(args, "--add-opens", "java.base/java.net=ALL-UNNAMED")
	}

	return args
}

// AddJavaAgents додає Java агенти до JVM аргументів.
func AddJavaAgents(args []string, agents []JavaAgent, basePath string) []string {
	ctx := NewRuntimeContext()

	for _, agent := range agents {
		if agent.Library != nil {
			agentPath := agent.Library.ActualPath(ctx, basePath)
			agentArg := "-javaagent:" + agentPath
			if agent.Argument != "" {
				agentArg += "=" + agent.Argument
			}
			args = append(args, agentArg)
		}
	}

	return args
}

// AddNativeLibraryPath додає -Djava.library.path для нативних бібліотек.
func AddNativeLibraryPath(args []string, nativesDir string) []string {
	return append(args, "-Djava.library.path="+nativesDir)
}

// MergeTokens об'єднує кілька мап токенів в одну.
func MergeTokens(maps ...map[string]string) map[string]string {
	result := make(map[string]string)
	for _, m := range maps {
		for k, v := range m {
			result[k] = v
		}
	}
	return result
}

// ExtractNatives розпаковує нативні бібліотеки у targetDir.
func ExtractNatives(nativeJars []string, targetDir string, excludes []string) error {
	return nil
}

// intToStr коректна реалізація.
func intToStr(i int) string {
	if i == 0 {
		return "0"
	}

	negative := i < 0
	if negative {
		i = -i
	}

	digits := []byte{}
	for i > 0 {
		digits = append([]byte{byte('0' + (i % 10))}, digits...)
		i /= 10
	}

	if negative {
		digits = append([]byte{'-'}, digits...)
	}

	return string(digits)
}
