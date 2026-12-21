package consts

import "database/sql"

var VERSION = "dev"
var COMMIT = "none"
var BUILD_TIME = "unknown"

var DATA_DIR string

var DB *sql.DB

var DEMO_MODE bool
