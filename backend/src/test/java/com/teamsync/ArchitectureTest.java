package com.teamsync;

import com.tngtech.archunit.core.importer.ClassFileImporter;
import org.junit.jupiter.api.Test;
import static com.tngtech.archunit.library.dependencies.SlicesRuleDefinition.slices;
import static com.tngtech.archunit.lang.syntax.ArchRuleDefinition.noClasses;

class ArchitectureTest {
    @Test void businessModulesMustNotFormCycles() {
        slices().matching("com.teamsync.(*)..").should().beFreeOfCycles()
                .check(new ClassFileImporter().importPackages("com.teamsync"));
    }
    @Test void controllersMustNotReachPersistenceDirectly() {
        noClasses().that().resideInAPackage("..api..")
                .should().dependOnClassesThat().resideInAPackage("..persistence..")
                .check(new ClassFileImporter().importPackages("com.teamsync"));
    }
    @Test void sharedFoundationMustNotDependOnBusinessModules() {
        noClasses().that().resideInAPackage("com.teamsync.shared..")
                .should().dependOnClassesThat().resideInAnyPackage("com.teamsync.identity..", "com.teamsync.project..")
                .check(new ClassFileImporter().importPackages("com.teamsync"));
    }
}
