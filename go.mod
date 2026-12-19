module pcb-exploder

go 1.20

require (
	github.com/engelsjk/polygol v0.0.0
	github.com/engelsjk/splay-tree v0.0.1 // indirect
	golang.org/x/text v0.14.0
)

replace github.com/engelsjk/polygol => ./third_party/polygol
replace github.com/engelsjk/splay-tree => ./third_party/splay-tree
