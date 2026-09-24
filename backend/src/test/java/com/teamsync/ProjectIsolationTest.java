package com.teamsync;

import com.teamsync.identity.application.IdentityService;
import com.teamsync.project.application.ProjectService;
import com.teamsync.project.persistence.ProjectMapper;
import com.teamsync.shared.api.BusinessException;
import org.junit.jupiter.api.Test;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.Mockito.*;

class ProjectIsolationTest {
    @Test void unreadableProjectsDoNotExposeWhetherTheyExist() {
        ProjectMapper mapper = mock(ProjectMapper.class);
        IdentityService identities = mock(IdentityService.class);
        ProjectService service = new ProjectService(mapper, identities);
        when(mapper.findVisible("hidden-project", "outsider")).thenReturn(null);
        assertThatThrownBy(() -> service.detail("outsider", "hidden-project"))
                .isInstanceOf(BusinessException.class).hasMessage("资源不存在或无权访问");
        verify(mapper, never()).roles(anyString(), anyString());
    }
    @Test void aPlatformAdminStillUsesMembershipScopedReads() {
        ProjectMapper mapper = mock(ProjectMapper.class);
        IdentityService identities = mock(IdentityService.class);
        when(identities.view("admin")).thenReturn(new IdentityService.AccountView("admin", "admin", "管理员", true));
        new ProjectService(mapper, identities).list("admin", 1, 20);
        verify(mapper).listVisible("admin", 20, 0);
        verify(mapper).countVisible("admin");
    }
}
