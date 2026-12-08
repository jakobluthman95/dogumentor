package main

import _ "embed"

// envTemplate is .env.example, built into the binary so `dgm init` works
// without a clone of the repo.
//
//go:embed .env.example
var envTemplate string
