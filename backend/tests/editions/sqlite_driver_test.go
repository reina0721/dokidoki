package editions_test

// Keep the in-process SQLite witness driver independently removable from
// the shared control process and its out-of-process Mongo witness.
import _ "modernc.org/sqlite"
