BINARY = sshmgr
PREFIX = /usr/local

.PHONY: build install clean

build:
	go build -o $(BINARY) .

install: build
	cp $(BINARY) $(PREFIX)/bin/
	@echo "Installed to $(PREFIX)/bin/$(BINARY)"

clean:
	rm -f $(BINARY)
