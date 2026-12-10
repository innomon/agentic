#include <stdint.h>
#include <stdlib.h>
#include <string.h>

#include "quickjs.h"
#include "search_js.h"

__attribute__((import_module("env"), import_name("log_msg")))
extern void host_log_msg(uint32_t ptr, uint32_t len);

__attribute__((import_module("env"), import_name("http_fetch")))
extern uint64_t host_http_fetch(uint32_t req_ptr, uint32_t req_len);

__attribute__((export_name("alloc")))
uint32_t wasm_alloc(uint32_t size) {
    if (size == 0) {
        size = 1;
    }
    void *ptr = malloc((size_t)size);
    return (uint32_t)(uintptr_t)ptr;
}

__attribute__((export_name("free")))
void wasm_free(uint32_t ptr, uint32_t size) {
    (void)size;
    if (ptr != 0) {
        free((void *)(uintptr_t)ptr);
    }
}

static JSValue js_log_msg(JSContext *ctx, JSValueConst this_val, int argc, JSValueConst *argv) {
    (void)this_val;
    if (argc < 1) {
        return JS_UNDEFINED;
    }
    size_t len = 0;
    const char *str = JS_ToCStringLen(ctx, &len, argv[0]);
    if (!str) {
        return JS_EXCEPTION;
    }
    host_log_msg((uint32_t)(uintptr_t)str, (uint32_t)len);
    JS_FreeCString(ctx, str);
    return JS_UNDEFINED;
}

static JSValue js_http_fetch(JSContext *ctx, JSValueConst this_val, int argc, JSValueConst *argv) {
    (void)this_val;
    if (argc < 1) {
        return JS_ThrowTypeError(ctx, "http_fetch requires 1 argument");
    }
    size_t req_len = 0;
    const char *req_str = JS_ToCStringLen(ctx, &req_len, argv[0]);
    if (!req_str) {
        return JS_EXCEPTION;
    }

    uint64_t packed = host_http_fetch((uint32_t)(uintptr_t)req_str, (uint32_t)req_len);
    JS_FreeCString(ctx, req_str);

    uint32_t resp_ptr = (uint32_t)(packed >> 32);
    uint32_t resp_len = (uint32_t)(packed & 0xFFFFFFFFu);
    if (resp_ptr == 0 || resp_len == 0) {
        return JS_NewString(ctx, "{\"error\":\"host http_fetch returned empty response\"}");
    }

    JSValue ret = JS_NewStringLen(ctx, (const char *)(uintptr_t)resp_ptr, (size_t)resp_len);
    free((void *)(uintptr_t)resp_ptr);
    return ret;
}

static uint64_t pack_result(const char *str, size_t len) {
    char *out = (char *)malloc(len > 0 ? len : 1);
    if (!out) {
        return 0;
    }
    if (len > 0) {
        memcpy(out, str, len);
    }
    return ((uint64_t)(uintptr_t)out << 32) | (uint64_t)(uint32_t)len;
}

__attribute__((export_name("run_tool")))
uint64_t run_tool(uint32_t in_ptr, uint32_t in_len) {
    JSRuntime *rt = JS_NewRuntime();
    if (!rt) {
        const char *err = "{\"error\":\"failed to create QuickJS runtime\"}";
        return pack_result(err, strlen(err));
    }

    JSContext *ctx = JS_NewContext(rt);
    if (!ctx) {
        JS_FreeRuntime(rt);
        const char *err = "{\"error\":\"failed to create QuickJS context\"}";
        return pack_result(err, strlen(err));
    }

    JSValue global = JS_GetGlobalObject(ctx);
    JS_SetPropertyStr(ctx, global, "log_msg", JS_NewCFunction(ctx, js_log_msg, "log_msg", 1));
    JS_SetPropertyStr(ctx, global, "http_fetch", JS_NewCFunction(ctx, js_http_fetch, "http_fetch", 1));

    JSValue eval_res = JS_Eval(ctx, (const char *)search_js, (size_t)search_js_len, "search.js", JS_EVAL_TYPE_GLOBAL);
    if (JS_IsException(eval_res)) {
        JS_FreeValue(ctx, eval_res);
        JS_FreeValue(ctx, global);
        JS_FreeContext(ctx);
        JS_FreeRuntime(rt);
        const char *err = "{\"error\":\"failed to evaluate search.js\"}";
        return pack_result(err, strlen(err));
    }
    JS_FreeValue(ctx, eval_res);

    JSValue search_fn = JS_GetPropertyStr(ctx, global, "search");
    JSValue input_val = JS_NewStringLen(ctx, (const char *)(uintptr_t)in_ptr, (size_t)in_len);
    JSValue call_res = JS_Call(ctx, search_fn, global, 1, &input_val);
    JS_FreeValue(ctx, input_val);
    JS_FreeValue(ctx, search_fn);
    JS_FreeValue(ctx, global);

    uint64_t packed = 0;
    if (JS_IsException(call_res)) {
        JSValue exc = JS_GetException(ctx);
        const char *exc_str = JS_ToCString(ctx, exc);
        char buf[512];
        int n = snprintf(buf, sizeof(buf), "{\"error\":\"JS exception: %s\"}", exc_str ? exc_str : "unknown");
        if (exc_str) {
            JS_FreeCString(ctx, exc_str);
        }
        JS_FreeValue(ctx, exc);
        packed = pack_result(buf, n > 0 ? (size_t)n : 0);
    } else {
        size_t out_len = 0;
        const char *out_str = JS_ToCStringLen(ctx, &out_len, call_res);
        if (out_str) {
            packed = pack_result(out_str, out_len);
            JS_FreeCString(ctx, out_str);
        } else {
            const char *err = "{\"error\":\"failed to convert JS result to string\"}";
            packed = pack_result(err, strlen(err));
        }
    }

    JS_FreeValue(ctx, call_res);
    JS_FreeContext(ctx);
    JS_FreeRuntime(rt);
    return packed;
}
