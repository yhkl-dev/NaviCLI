
run:
	go run main.go

build:
	go build -o navicli .

# README screenshots. Needs `brew install vhs`; run from the repository root
# because the tapes reference ./navicli and screenshot/ relative to it.
.PHONY: screenshots demo
screenshots: build
	vhs screenshot/tapes/screenshots.tape

demo: build
	vhs screenshot/tapes/demo.tape
