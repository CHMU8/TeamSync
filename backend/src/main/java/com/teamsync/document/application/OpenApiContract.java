package com.teamsync.document.application;

import com.teamsync.shared.api.BusinessException;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Component;
import org.yaml.snakeyaml.LoaderOptions;
import org.yaml.snakeyaml.Yaml;
import org.yaml.snakeyaml.constructor.SafeConstructor;
import tools.jackson.databind.json.JsonMapper;
import java.nio.charset.StandardCharsets;
import java.util.Map;
import java.util.Set;

@Component
public class OpenApiContract {
    private static final JsonMapper JSON = JsonMapper.builder().build();
    private static final Set<String> METHODS = Set.of("get", "post", "put", "patch", "delete", "head", "options", "trace");
    public String normalize(String source) {
        if (source == null || source.isBlank()) return null;
        if (source.getBytes(StandardCharsets.UTF_8).length > 1_048_576) throw invalid("OpenAPI 契约不能超过 1 MiB");
        Object parsed;
        try {
            if (source.stripLeading().startsWith("{")) parsed = JSON.readValue(source, Map.class);
            else {
                LoaderOptions options = new LoaderOptions();
                options.setAllowDuplicateKeys(false);
                options.setMaxAliasesForCollections(20);
                options.setNestingDepthLimit(40);
                options.setCodePointLimit(1_048_576);
                parsed = new Yaml(new SafeConstructor(options)).load(source);
            }
            validate(parsed);
            return JSON.writeValueAsString(parsed);
        } catch (BusinessException ex) {
            throw ex;
        } catch (Exception ex) {
            throw invalid("OpenAPI 文件不是有效的 JSON/YAML 契约");
        }
    }
    private static void validate(Object parsed) {
        if (!(parsed instanceof Map<?, ?> root)) throw invalid("OpenAPI 根节点必须是对象");
        String version = string(root.get("openapi"));
        if (!version.matches("3\\.[0-9]+\\.[0-9]+")) throw invalid("仅支持 OpenAPI 3.x 契约");
        if (!(root.get("info") instanceof Map<?, ?> info) || string(info.get("title")).isBlank()
                || string(info.get("version")).isBlank()) throw invalid("OpenAPI info 需要 title 和 version");
        if (!(root.get("paths") instanceof Map<?, ?> paths)) throw invalid("OpenAPI paths 必须是对象");
        for (var path : paths.entrySet()) {
            if (!(path.getKey() instanceof String name) || !name.startsWith("/")) throw invalid("OpenAPI 路径必须以 / 开头");
            if (!(path.getValue() instanceof Map<?, ?> item)) throw invalid("OpenAPI 路径定义必须是对象");
            for (var operation : item.entrySet()) {
                if (!METHODS.contains(String.valueOf(operation.getKey()))) continue;
                if (!(operation.getValue() instanceof Map<?, ?> fields)
                        || !(fields.get("responses") instanceof Map<?, ?> responses) || responses.isEmpty())
                    throw invalid("每个接口方法都需要非空 responses");
            }
        }
        validateRefs(parsed, parsed, 0);
    }
    private static void validateRefs(Object node, Object root, int depth) {
        if (depth > 40) throw invalid("OpenAPI 嵌套层级过深");
        if (node instanceof Map<?, ?> map) {
            Object ref = map.get("$ref");
            if (ref != null && (!string(ref).startsWith("#/") || string(ref).length() > 500))
                throw invalid("仅支持契约内部的 $ref，不读取外部地址");
            if (ref != null && !pointerExists(root, string(ref))) throw invalid("OpenAPI $ref 指向不存在的节点");
            for (Object value : map.values()) validateRefs(value, root, depth + 1);
        } else if (node instanceof Iterable<?> values) {
            for (Object value : values) validateRefs(value, root, depth + 1);
        }
    }
    private static boolean pointerExists(Object root, String pointer) {
        Object current = root;
        for (String segment : pointer.substring(2).split("/", -1)) {
            String key = segment.replace("~1", "/").replace("~0", "~");
            if (current instanceof Map<?, ?> map) current = map.get(key);
            else if (current instanceof java.util.List<?> list) {
                try { current = list.get(Integer.parseInt(key)); }
                catch (NumberFormatException | IndexOutOfBoundsException ex) { return false; }
            } else return false;
            if (current == null) return false;
        }
        return true;
    }
    private static String string(Object value) { return value instanceof String text ? text : ""; }
    private static BusinessException invalid(String message) {
        return new BusinessException(HttpStatus.BAD_REQUEST, "OPENAPI_INVALID", message);
    }
}
