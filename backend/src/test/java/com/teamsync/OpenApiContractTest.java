package com.teamsync;

import com.teamsync.document.application.OpenApiContract;
import com.teamsync.shared.api.BusinessException;
import org.junit.jupiter.api.Test;
import static org.assertj.core.api.Assertions.*;

class OpenApiContractTest {
    private final OpenApiContract contract = new OpenApiContract();

    @Test void acceptsYamlAndResolvesInternalReferencesWithoutFetchingExternalSources() {
        String source = """
                openapi: 3.1.0
                info: {title: Sample, version: 1.0.0}
                paths:
                  /ping:
                    get:
                      responses:
                        '200':
                          $ref: '#/components/responses/Ok'
                components:
                  responses:
                    Ok: {description: ready}
                """;
        assertThat(contract.normalize(source)).contains("\"openapi\":\"3.1.0\"", "\"#/components/responses/Ok\"");
        assertThatThrownBy(() -> contract.normalize(source.replace("responses/Ok", "responses/Missing")))
                .isInstanceOf(BusinessException.class).hasMessageContaining("不存在");
        assertThatThrownBy(() -> contract.normalize(source.replace("#/components/responses/Ok", "https://example.org/response")))
                .isInstanceOf(BusinessException.class).hasMessageContaining("外部地址");
    }
}
