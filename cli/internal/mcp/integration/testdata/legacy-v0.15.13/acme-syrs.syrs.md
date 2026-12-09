---
title: "Acme syrs example"
status: draft
---

## System Purpose and Scope

What the system does and why it exists.

### System Boundary

What is inside vs. outside the system:

- Inside: Components, services, and capabilities owned by this system
- Outside: External systems, users, and services the system interacts with

## System Overview

High-level description of the system architecture — major components, data flows, and deployment topology.

## System Requirements

### Functional Requirements

| ID | Requirement | Description | Priority | Verification Method |
|----|-------------|-------------|----------|---------------------|
| SyR-F-001 | Requirement 1 | Description | P0/P1/P2 | Test / Inspection / Analysis / Demo |
| SyR-F-002 | Requirement 2 | Description | P0/P1/P2 | Test / Inspection / Analysis / Demo |

### Usability Requirements

| ID | Requirement | Target | Verification Method |
|----|-------------|--------|---------------------|
| SyR-U-001 | Requirement 1 | Target value | Method |
| SyR-U-002 | Requirement 2 | Target value | Method |

### Performance Requirements

| ID | Requirement | Metric | Target | Verification Method |
|----|-------------|--------|--------|---------------------|
| SyR-P-001 | Throughput | req/s | Value | Load test |
| SyR-P-002 | Latency | ms (P95) | Value | Load test |
| SyR-P-003 | Resource usage | CPU/Memory | Value | Monitoring |

### Security Requirements

| ID | Requirement | Description | Verification Method |
|----|-------------|-------------|---------------------|
| SyR-S-001 | Requirement 1 | Description | Pen test / Audit / Review |
| SyR-S-002 | Requirement 2 | Description | Pen test / Audit / Review |

### Reliability Requirements

| ID | Requirement | Metric | Target | Verification Method |
|----|-------------|--------|--------|---------------------|
| SyR-R-001 | Availability | Uptime % | Value | Monitoring |
| SyR-R-002 | MTTR | Hours | Value | Incident review |
| SyR-R-003 | Data durability | RPO/RTO | Value | DR test |

### Information Management Requirements

| ID | Requirement | Description | Verification Method |
|----|-------------|-------------|---------------------|
| SyR-I-001 | Data retention | How long data must be stored before archival/deletion | Audit |
| SyR-I-002 | Data privacy | PII handling, anonymization, access control | Review / Pen test |
| SyR-I-003 | Data backup | Backup frequency, recovery procedures | DR test |

## System Interfaces

### User Interfaces

| Interface | Description | Format / Protocol |
|-----------|-------------|-------------------|
| UI 1 | Description | Web / Mobile / CLI |
| UI 2 | Description | Web / Mobile / CLI |

### System-to-System Interfaces

| Interface | External System | Direction | Protocol | Data Format |
|-----------|-----------------|-----------|----------|-------------|
| Interface 1 | System name | In / Out / Bidirectional | REST / gRPC / Event | JSON / Protobuf |
| Interface 2 | System name | In / Out / Bidirectional | REST / gRPC / Event | JSON / Protobuf |

### Hardware Interfaces

If applicable — physical devices, sensors, actuators.

## System Operations

### Modes and States

| Mode / State | Description | Transitions | Behavior |
|--------------|-------------|-------------|----------|
| Normal | Full system operation | Default | All features available |
| Degraded | Partial capability | Trigger: failure condition | Graceful degradation strategy |
| Maintenance | Planned downtime | Trigger: operator command | Controlled shutdown/startup |

### Physical and Environmental

- Operating conditions (temperature, network, power)
- Physical deployment constraints
- Geographic distribution requirements

## Policy and Regulation

- Applicable industry standards and regulations
- Certification requirements
- Data residency and sovereignty constraints

## Life Cycle Sustainment

- Maintenance strategy and schedule
- Support tiers and SLA targets
- Evolution and extensibility approach
- End-of-life considerations

## Assumptions and Dependencies

| ID | Type | Description | Risk if Invalid |
|----|------|-------------|-----------------|
| A-001 | Assumption | Description | Impact |
| D-001 | Dependency | Description | Impact |

## Verification Approach

| Requirement ID | Verification Method | Acceptance Criteria |
|----------------|---------------------|---------------------|
| SyR-F-001 | Test / Inspection / Analysis / Demo | Criteria |
| SyR-P-001 | Load test | Criteria |
| SyR-S-001 | Penetration test | Criteria |

## Traceability

This SyRS decomposes requirements from the stakeholder requirements specification via `implements` relation:

- StRS: [link to stakeholder requirements specification]

| SyRS Requirement | Source Document | Source Requirement |
|------------------|-----------------|---------------------|
| SyR-F-001 | StRS | Source ID or section |
| SyR-P-001 | StRS | Source ID or section |
