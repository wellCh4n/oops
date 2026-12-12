# 工作原理

[English](architecture.md) · [返回 README](README.zh.md)

## 应用构建与部署流水线

```mermaid
flowchart TD
    Start([用户触发部署]) --> Src{源码类型}
    Src -->|GIT| Fetch["① 拉取<br/>git clone"]
    Src -->|ZIP| Upload["上传 ZIP<br/>（预签名 S3 URL）"]
    Upload --> FetchZ["① 拉取<br/>curl 从 S3 下载"]
    Src -->|IMAGE| Mode{部署模式}
    Fetch --> Dockerfile["② Dockerfile<br/>（可选内联 USER Dockerfile）"]
    FetchZ --> Dockerfile
    Dockerfile --> Compile["③ 编译<br/>（可选按环境构建命令）"]
    Compile --> Publish["④ 推送<br/>Buildah 构建并推送"]
    Publish --> Scan{"Job 结果<br/>（K8s Informer / 10s 巡检）"}
    Scan -->|失败| Err([错误 ❌])
    Scan -->|成功| Mode
    Mode -->|手动| Wait([BUILD_SUCCEEDED ⏸️<br/>等待手动触发])
    Mode -->|立即| Deploy["部署 K8s 资源<br/>StatefulSet · Service · IngressRoute"]
    Wait --> Deploy
    Deploy --> Rollout{"发布健康检查<br/>（K8s Informer / 10s 巡检）"}
    Rollout -->|就绪| Ok([部署成功 ✅])
    Rollout -->|失败 / 超时| Err

    style Start fill:#4CAF50,color:#fff
    style Ok fill:#4CAF50,color:#fff
    style Err fill:#f44336,color:#fff
    style Wait fill:#FF9800,color:#fff
```

## 流水线状态机

```mermaid
stateDiagram-v2
    direction TB
    [*] --> INITIALIZED: 流水线创建
    INITIALIZED --> RUNNING: K8s Job 提交
    INITIALIZED --> BUILD_SUCCEEDED: IMAGE 源码（手动模式）
    INITIALIZED --> DEPLOYING: 回滚 / IMAGE（立即模式）

    RUNNING --> BUILD_SUCCEEDED: Job 成功<br/>(手动模式)
    RUNNING --> DEPLOYING: Job 成功<br/>(立即部署模式)
    RUNNING --> ERROR: Job 失败
    RUNNING --> STOPPED: 用户取消

    BUILD_SUCCEEDED --> DEPLOYING: 用户触发部署
    BUILD_SUCCEEDED --> STOPPED: 用户取消

    DEPLOYING --> ROLLING_OUT: K8s 资源已应用
    DEPLOYING --> ERROR: 部署失败
    DEPLOYING --> STOPPED: 用户取消

    ROLLING_OUT --> SUCCEEDED: 发布就绪
    ROLLING_OUT --> ERROR: 发布失败

    SUCCEEDED --> [*]
    ERROR --> [*]
    STOPPED --> [*]
```
