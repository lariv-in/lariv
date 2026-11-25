package fragments

// nameSearchSchema tells the Lucene editor which fields the filesystem search accepts. It must
// match the field exposed by lib/search.go, so unknown fields are flagged while typing.
const nameSearchSchema = `{"fields":[{"name":"name"}]}`
