package com.teamsync.project.application;

import org.junit.jupiter.api.Test;
import static org.assertj.core.api.Assertions.assertThat;

class ProjectKeysTest {
    @Test void derivesReadableInitialsAndKeepsKeysWithinDatabaseLimit() {
        assertThat(ProjectKeys.initials("浙工业")).isEqualTo("ZGY");
        assertThat(ProjectKeys.initials("一期")).isEqualTo("YQ");
        assertThat(ProjectKeys.initials("A系统")).isEqualTo("AXT");
        assertThat(ProjectKeys.initials("TeamSync 开发平台")).isEqualTo("TSKFPT");
        assertThat(ProjectKeys.candidate("ABCDEFGHIJKL", 2)).isEqualTo("ABCDEFGHIJK2");
    }
}
