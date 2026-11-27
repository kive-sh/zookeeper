### zkCli

```bash
zkCli.sh -server {{endpoints}} \
  -zk-op-tls.protocol=TLSv1.2 \
  -zk-op-tls.keystore.location={{pem}} \
  -zk-op-tls.truststore.location={{ca}}
```

### zkCli (in container)

```bash
podman exec -it <container> connect
```
