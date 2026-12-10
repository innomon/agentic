WASI_SDK ?= /home/innomon/rtm/wasi-sdk
QUICKJS_DIR ?= /home/innomon/sandbox/quickjs
QUICKJS_BUILD ?= $(QUICKJS_DIR)/build-wasi

CC := $(WASI_SDK)/bin/clang
CFLAGS := --target=wasm32-wasi --sysroot=$(WASI_SDK)/share/wasi-sysroot \
	-O2 -Wall -Wextra -I$(QUICKJS_DIR) -I.
LDFLAGS := -mexec-model=reactor -Wl,--no-entry \
	-Wl,--export=alloc -Wl,--export=run_tool \
	-Wl,--allow-undefined

.PHONY: all clean

all: search.wasm

search_js.h: search.js
	python3 -c 'data = open("search.js", "rb").read(); \
		hexbytes = ", ".join(f"0x{b:02x}" for b in data); \
		open("search_js.h", "w").write(f"static const unsigned char search_js[] = {{{hexbytes}}};\nstatic const unsigned int search_js_len = {len(data)};\n")'

search.wasm: search_tool.c search_js.h $(QUICKJS_BUILD)/libqjs.a
	$(CC) $(CFLAGS) $(LDFLAGS) -o $@ search_tool.c $(QUICKJS_BUILD)/libqjs.a -lm

clean:
	rm -f search.wasm search_js.h
