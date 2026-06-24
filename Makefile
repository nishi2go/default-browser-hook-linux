PREFIX ?= $(HOME)/.local
BINDIR ?= $(PREFIX)/bin
DATADIR ?= $(PREFIX)/share
DESKTOPDIR ?= $(DATADIR)/applications
ICONDIR ?= $(DATADIR)/icons/hicolor/scalable/apps
BINARY := default-browser-hook
PACKAGE := ./cmd/default-browser-hook
ICON := assets/$(BINARY).svg
DESKTOP_FILE := $(DESKTOPDIR)/$(BINARY).desktop

.PHONY: build install uninstall clean test

build:
	go build -o $(BINARY) $(PACKAGE)

install:
	install -d $(BINDIR) $(DESKTOPDIR) $(ICONDIR)
	go build -o $(BINDIR)/$(BINARY) $(PACKAGE)
	install -m 0644 $(ICON) $(ICONDIR)/$(BINARY).svg
	{ \
		printf '%s\n' '[Desktop Entry]'; \
		printf '%s\n' 'Type=Application'; \
		printf '%s\n' 'Name=Default Browser Hook'; \
		printf '%s\n' 'Comment=Route URLs to configured browsers'; \
		printf '%s\n' 'Icon=$(BINARY)'; \
		printf '%s\n' 'Exec=$(BINDIR)/$(BINARY) %u'; \
		printf '%s\n' 'Terminal=false'; \
		printf '%s\n' 'NoDisplay=true'; \
		printf '%s\n' 'MimeType=x-scheme-handler/http;x-scheme-handler/https;'; \
	} > $(DESKTOP_FILE)

uninstall:
	rm -f $(BINDIR)/$(BINARY)
	rm -f $(ICONDIR)/$(BINARY).svg
	rm -f $(DESKTOP_FILE)

clean:
	rm -f $(BINARY)

test:
	go test ./...
