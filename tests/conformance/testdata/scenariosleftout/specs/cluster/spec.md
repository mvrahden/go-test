# cluster Specification

## Purpose
Scenarios whose every test is left out of a plain build.

## Requirements

### Requirement: Drains
The cluster SHALL survive a drain.

#### Scenario: A drain
- **WHEN** a node is drained
- **THEN** moves its pods
