GO ?= go
CGO_ENABLED ?= 0

.PHONY: run test build clean auth-status

run:
	CGO_ENABLED=$(CGO_ENABLED) $(GO) run . $(ARGS)

test:
	CGO_ENABLED=$(CGO_ENABLED) $(GO) test ./...

build:
	CGO_ENABLED=$(CGO_ENABLED) $(GO) build -o bin/unstar .

clean:
	CGO_ENABLED=$(CGO_ENABLED) $(GO) run . clean $(ARGS)

auth-status:
	CGO_ENABLED=$(CGO_ENABLED) $(GO) run . auth status
