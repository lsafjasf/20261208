package mockdata

import _ "embed"

//go:embed replay.json
var ReplayJSON []byte

const ReplayName = "replay.json"
