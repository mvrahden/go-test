# app Specification

## Purpose
Scenarios whose tests some builds leave out.

## Requirements

### Requirement: Rehearsals
The app SHALL survive a rehearsal.

#### Scenario: A start
- **WHEN** the app starts
- **THEN** listens

#### Scenario: A failover
- **WHEN** the primary fails
- **THEN** promotes the standby

#### Scenario: A dry run
- **WHEN** nothing is rehearsed
- **THEN** touches no cluster

#### Scenario: Another platform
- **WHEN** the host is a NetBSD
- **THEN** starts there

#### Scenario: A torn file
- **WHEN** a file is torn
- **THEN** cannot be read

#### Scenario: No test at all
- **WHEN** nobody wrote a test
- **THEN** reads as unbound
