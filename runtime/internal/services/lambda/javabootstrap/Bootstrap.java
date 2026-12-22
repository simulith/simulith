import java.io.IOException;
import java.io.InputStream;
import java.lang.reflect.Method;
import java.lang.reflect.Modifier;
import java.nio.charset.StandardCharsets;
import java.util.LinkedHashMap;
import java.util.Map;

/**
 * Simulith local Lambda Java invoke bootstrap (no external deps).
 */
public final class Bootstrap {
    private Bootstrap() {}

    public static void main(String[] args) throws Exception {
        String className = env("SIMULITH_HANDLER_CLASS");
        String methodName = env("SIMULITH_HANDLER_METHOD");
        String eventJson = readStdin();
        long deadlineMs = System.currentTimeMillis()
                + Long.parseLong(envOr("SIMULITH_REMAINING_MS", "3000"));
        HandlerContext ctx = new HandlerContext(deadlineMs);

        Class<?> clazz = Class.forName(className);
        Object target = clazz.getDeclaredConstructor().newInstance();
        Method method = findMethod(clazz, methodName);
        Object result = invokeHandler(method, target, eventJson, ctx);
        System.out.print(encodeResult(result));
    }

    private static Method findMethod(Class<?> clazz, String methodName) throws NoSuchMethodException {
        Method fallback = null;
        for (Method m : clazz.getMethods()) {
            if (!m.getName().equals(methodName) || Modifier.isStatic(m.getModifiers())) {
                continue;
            }
            Class<?>[] params = m.getParameterTypes();
            if (params.length == 0) {
                fallback = m;
                continue;
            }
            if (params.length == 1 && isEventType(params[0])) {
                return m;
            }
            if (params.length == 2 && isEventType(params[0]) && HandlerContext.class.equals(params[1])) {
                return m;
            }
        }
        if (fallback != null) {
            return fallback;
        }
        throw new NoSuchMethodException("handler method not found: " + methodName);
    }

    private static boolean isEventType(Class<?> t) {
        return String.class.equals(t) || Map.class.equals(t) || Object.class.equals(t);
    }

    private static Object invokeHandler(Method method, Object target, String eventJson, HandlerContext ctx)
            throws Exception {
        Class<?>[] params = method.getParameterTypes();
        if (params.length == 0) {
            return method.invoke(target);
        }
        Object arg0 = decodeEvent(params[0], eventJson);
        if (params.length == 1) {
            return method.invoke(target, arg0);
        }
        return method.invoke(target, arg0, ctx);
    }

    @SuppressWarnings("unchecked")
    private static Object decodeEvent(Class<?> paramType, String eventJson) {
        if (String.class.equals(paramType)) {
            return eventJson;
        }
        if (Map.class.equals(paramType) || Object.class.equals(paramType)) {
            return SimpleJson.parseObject(eventJson);
        }
        throw new IllegalArgumentException("unsupported handler parameter type: " + paramType.getName());
    }

    private static String encodeResult(Object result) {
        if (result == null) {
            return "null";
        }
        if (result instanceof String) {
            String s = (String) result;
            if (SimpleJson.looksLikeJsonValue(s)) {
                return s;
            }
            return SimpleJson.quote(s);
        }
        if (result instanceof Map) {
            return SimpleJson.stringify((Map<?, ?>) result);
        }
        if (result instanceof Number || result instanceof Boolean) {
            return result.toString();
        }
        return SimpleJson.quote(String.valueOf(result));
    }

    private static String env(String key) {
        String v = System.getenv(key);
        if (v == null || v.isEmpty()) {
            throw new IllegalArgumentException("missing env: " + key);
        }
        return v;
    }

    private static String envOr(String key, String def) {
        String v = System.getenv(key);
        return v == null || v.isEmpty() ? def : v;
    }

    private static String readStdin() throws IOException {
        InputStream in = System.in;
        byte[] buf = in.readAllBytes();
        if (buf.length == 0) {
            return "{}";
        }
        return new String(buf, StandardCharsets.UTF_8);
    }

    /** Minimal JSON reader/writer for invoke payloads (objects, strings, numbers, bool, null). */
    static final class SimpleJson {
        private SimpleJson() {}

        static boolean looksLikeJsonValue(String s) {
            String t = s.trim();
            return t.startsWith("{") || t.startsWith("[") || "null".equals(t)
                    || "true".equals(t) || "false".equals(t) || t.matches("-?\\d+(\\.\\d+)?");
        }

        static Map<String, Object> parseObject(String json) {
            Parser p = new Parser(json.trim());
            Object v = p.parseValue();
            if (!(v instanceof Map)) {
                throw new IllegalArgumentException("event must be a JSON object");
            }
            @SuppressWarnings("unchecked")
            Map<String, Object> m = (Map<String, Object>) v;
            return m;
        }

        static String stringify(Map<?, ?> map) {
            StringBuilder sb = new StringBuilder("{");
            boolean first = true;
            for (Map.Entry<?, ?> e : map.entrySet()) {
                if (!first) {
                    sb.append(',');
                }
                first = false;
                sb.append(quote(String.valueOf(e.getKey()))).append(':').append(value(e.getValue()));
            }
            sb.append('}');
            return sb.toString();
        }

        static String quote(String s) {
            StringBuilder sb = new StringBuilder("\"");
            for (int i = 0; i < s.length(); i++) {
                char c = s.charAt(i);
                switch (c) {
                    case '\\':
                        sb.append("\\\\");
                        break;
                    case '"':
                        sb.append("\\\"");
                        break;
                    case '\n':
                        sb.append("\\n");
                        break;
                    case '\r':
                        sb.append("\\r");
                        break;
                    case '\t':
                        sb.append("\\t");
                        break;
                    default:
                        sb.append(c);
                        break;
                }
            }
            sb.append('"');
            return sb.toString();
        }

        private static String value(Object v) {
            if (v == null) {
                return "null";
            }
            if (v instanceof String) {
                return quote((String) v);
            }
            if (v instanceof Boolean || v instanceof Number) {
                return v.toString();
            }
            if (v instanceof Map) {
                @SuppressWarnings("unchecked")
                Map<?, ?> m = (Map<?, ?>) v;
                return stringify(m);
            }
            return quote(String.valueOf(v));
        }

        private static final class Parser {
            private final String s;
            private int i;

            Parser(String s) {
                this.s = s;
            }

            Object parseValue() {
                skipWs();
                if (i >= s.length()) {
                    return null;
                }
                char c = s.charAt(i);
                if (c == '{') {
                    return parseObject();
                }
                if (c == '"') {
                    return parseString();
                }
                if (c == 't' || c == 'f') {
                    return parseBool();
                }
                if (c == 'n') {
                    return parseNull();
                }
                return parseNumber();
            }

            private Map<String, Object> parseObject() {
                expect('{');
                Map<String, Object> m = new LinkedHashMap<>();
                skipWs();
                if (peek('}')) {
                    i++;
                    return m;
                }
                while (true) {
                    skipWs();
                    String key = parseString();
                    skipWs();
                    expect(':');
                    m.put(key, parseValue());
                    skipWs();
                    if (peek('}')) {
                        i++;
                        break;
                    }
                    expect(',');
                }
                return m;
            }

            private String parseString() {
                expect('"');
                StringBuilder sb = new StringBuilder();
                while (i < s.length()) {
                    char c = s.charAt(i++);
                    if (c == '"') {
                        return sb.toString();
                    }
                    if (c == '\\') {
                        if (i >= s.length()) {
                            break;
                        }
                        char esc = s.charAt(i++);
                        switch (esc) {
                            case '"':
                            case '\\':
                            case '/':
                                sb.append(esc);
                                break;
                            case 'n':
                                sb.append('\n');
                                break;
                            case 'r':
                                sb.append('\r');
                                break;
                            case 't':
                                sb.append('\t');
                                break;
                            default:
                                sb.append(esc);
                                break;
                        }
                    } else {
                        sb.append(c);
                    }
                }
                throw new IllegalArgumentException("unterminated string");
            }

            private Object parseNumber() {
                int start = i;
                if (peek('-')) {
                    i++;
                }
                while (i < s.length() && Character.isDigit(s.charAt(i))) {
                    i++;
                }
                if (i < s.length() && s.charAt(i) == '.') {
                    i++;
                    while (i < s.length() && Character.isDigit(s.charAt(i))) {
                        i++;
                    }
                    return Double.parseDouble(s.substring(start, i));
                }
                return Long.parseLong(s.substring(start, i));
            }

            private Boolean parseBool() {
                if (s.startsWith("true", i)) {
                    i += 4;
                    return true;
                }
                if (s.startsWith("false", i)) {
                    i += 5;
                    return false;
                }
                throw new IllegalArgumentException("invalid boolean");
            }

            private Object parseNull() {
                if (s.startsWith("null", i)) {
                    i += 4;
                    return null;
                }
                throw new IllegalArgumentException("invalid null");
            }

            private void skipWs() {
                while (i < s.length() && Character.isWhitespace(s.charAt(i))) {
                    i++;
                }
            }

            private void expect(char c) {
                skipWs();
                if (i >= s.length() || s.charAt(i) != c) {
                    throw new IllegalArgumentException("expected '" + c + "' at " + i);
                }
                i++;
            }

            private boolean peek(char c) {
                skipWs();
                return i < s.length() && s.charAt(i) == c;
            }
        }
    }
}
