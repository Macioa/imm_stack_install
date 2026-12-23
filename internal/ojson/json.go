package ojson

// AsJson ports asJson (utils/json.ts): an object as the JSON files a project holds, indented by
// two and ending in a newline. An Object keeps its key order, as JSON.stringify does.
func AsJson(config Object) string { return string(config.Marshal()) + "\n" }
