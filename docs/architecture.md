# How OOPS Works

[中文](architecture.zh.md) · [Back to README](../README.md)

## Application Build & Deploy Pipeline

```mermaid
flowchart TD
    Start([User triggers deploy]) --> Src{Source}
    Src -->|GIT| Fetch["① Fetch<br/>git clone"]
    Src -->|ZIP| Upload["Upload ZIP<br/>(presigned S3 URL)"]
    Upload --> FetchZ["① Fetch<br/>curl from S3"]
    Src -->|IMAGE| Mode{Deploy mode}
    Fetch --> Dockerfile["② Dockerfile<br/>(optional inline USER Dockerfile)"]
    FetchZ --> Dockerfile
    Dockerfile --> Compile["③ Compile<br/>(optional per-env command)"]
    Compile --> Publish["④ Publish<br/>Buildah build & push"]
    Publish --> Scan{"Job result<br/>(K8s Informer / 10s scan)"}
    Scan -->|Failed| Err([ERROR ❌])
    Scan -->|Succeeded| Mode
    Mode -->|MANUAL| Wait([BUILD_SUCCEEDED ⏸️<br/>awaits trigger])
    Mode -->|IMMEDIATE| Deploy["Apply K8s<br/>StatefulSet · Service · IngressRoute"]
    Wait --> Deploy
    Deploy --> Rollout{"Rollout health<br/>(K8s Informer / 10s scan)"}
    Rollout -->|Ready| Ok([SUCCEEDED ✅])
    Rollout -->|Failed / timeout| Err

    style Start fill:#4CAF50,color:#fff
    style Ok fill:#4CAF50,color:#fff
    style Err fill:#f44336,color:#fff
    style Wait fill:#FF9800,color:#fff
```

## Pipeline State Machine

```mermaid
stateDiagram-v2
    direction TB
    [*] --> INITIALIZED: Pipeline created
    INITIALIZED --> RUNNING: K8s Job submitted
    INITIALIZED --> BUILD_SUCCEEDED: IMAGE source (MANUAL mode)
    INITIALIZED --> DEPLOYING: Rollback / IMAGE (IMMEDIATE)

    RUNNING --> BUILD_SUCCEEDED: Job succeeded<br/>(MANUAL mode)
    RUNNING --> DEPLOYING: Job succeeded<br/>(IMMEDIATE mode)
    RUNNING --> ERROR: Job failed
    RUNNING --> STOPPED: User cancels

    BUILD_SUCCEEDED --> DEPLOYING: User triggers deploy
    BUILD_SUCCEEDED --> STOPPED: User cancels

    DEPLOYING --> ROLLING_OUT: K8s resources applied
    DEPLOYING --> ERROR: Deploy failed
    DEPLOYING --> STOPPED: User cancels

    ROLLING_OUT --> SUCCEEDED: Rollout ready
    ROLLING_OUT --> ERROR: Rollout failed

    SUCCEEDED --> [*]
    ERROR --> [*]
    STOPPED --> [*]
```
