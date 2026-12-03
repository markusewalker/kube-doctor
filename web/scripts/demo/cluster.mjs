import http from 'node:http'

const owner = (kind, name) => ({ ownerReferences: [{ apiVersion: 'apps/v1', kind, name, uid: `${kind}-${name}` }] })
const meta = (namespace, name, extra = {}) => ({ name, namespace, creationTimestamp: '2026-12-02T08:00:00Z', ...extra })
const list = (kind, items) => ({ kind, apiVersion: /^(Deployment|ReplicaSet)/.test(kind) ? 'apps/v1' : 'v1', items })

// node is a function that creates a pretend Kubernetes node object with the specified name, roles, and readiness status.
function node(name, roles, ready) {
  const labels = Object.fromEntries(roles.map((role) => [`node-role.kubernetes.io/${role}`, '']))

  return {
    metadata: { name, labels, creationTimestamp: '2026-11-20T08:00:00Z' },
    status: {
      conditions: [{ type: 'Ready', status: ready ? 'True' : 'False' }],
      nodeInfo: { osImage: 'Ubuntu 24.04.5 LTS', containerRuntimeVersion: 'containerd://1.7.27', kubeletVersion: 'v1.36.5+k3s1' },
    },
  }
}

// running is a function that creates a pretend Kubernetes pod object in the Running phase.
function running(namespace, name, rs, nodeName) {
  return {
    metadata: meta(namespace, name, owner('ReplicaSet', rs)),
    spec: { nodeName },
    status: { phase: 'Running', containerStatuses: [{ name: 'app', ready: true, restartCount: 0, state: { running: {} } }] },
  }
}

// state is a function that returns the pretend cluster state, including deployments, replica sets, and pods.
function state(fixed) {
  const deployment = (namespace, name, replicas, available) => ({
    metadata: meta(namespace, name),
    spec: { replicas },
    status: { replicas, updatedReplicas: replicas, readyReplicas: available, availableReplicas: available },
  })

  const replicaSet = (namespace, name, deploy, replicas, available) => ({
    metadata: meta(namespace, name, owner('Deployment', deploy)),
    spec: { replicas },
    status: { replicas, readyReplicas: available, availableReplicas: available },
  })

  const crashing = {
    metadata: meta('shop', 'api-5c8d7-x2k9q', owner('ReplicaSet', 'api-5c8d7')),
    spec: { nodeName: 'worker-1' },
    status: {
      phase: 'Running',
      containerStatuses: [
        {
          name: 'api',
          ready: false,
          restartCount: 14,
          state: { waiting: { reason: 'CrashLoopBackOff', message: 'back-off 5m0s restarting failed container' } },
          lastState: { terminated: { reason: 'OOMKilled', exitCode: 137 } },
        },
      ],
    },
  }

  const pulling = {
    metadata: meta('shop', 'payments-6b4f9-m7t2p', owner('ReplicaSet', 'payments-6b4f9')),
    spec: { nodeName: 'worker-1' },
    status: {
      phase: 'Pending',
      containerStatuses: [
        {
          name: 'payments',
          ready: false,
          restartCount: 0,
          state: { waiting: { reason: 'ImagePullBackOff', message: 'Back-off pulling image "registry.example.com/shop/payments:v2.4.l"' } },
        },
      ],
    },
  }

  const pods = [
    running('shop', 'web-7d9c4-4hq2v', 'web-7d9c4', 'worker-1'),
    running('shop', 'web-7d9c4-9wz6s', 'web-7d9c4', 'worker-1'),
    running('shop', 'web-7d9c4-tn8bk', 'web-7d9c4', 'cp-1'),
    running('shop', 'api-5c8d7-d4m1c', 'api-5c8d7', 'cp-1'),
    running('kube-system', 'coredns-6c7b9-r5x8j', 'coredns-6c7b9', 'cp-1'),
  ]

  const deployments = [deployment('shop', 'web', 3, 3), deployment('kube-system', 'coredns', 1, 1)]
  const replicaSets = [replicaSet('shop', 'web-7d9c4', 'web', 3, 3), replicaSet('kube-system', 'coredns-6c7b9', 'coredns', 1, 1)]

  if (fixed) {
    pods.push(running('shop', 'api-5c8d7-x2k9q', 'api-5c8d7', 'worker-1'), running('shop', 'payments-6b4f9-m7t2p', 'payments-6b4f9', 'worker-1'), running('shop', 'payments-6b4f9-c8v3d', 'payments-6b4f9', 'cp-1'))
    deployments.push(deployment('shop', 'api', 2, 2), deployment('shop', 'payments', 2, 2))
    replicaSets.push(replicaSet('shop', 'api-5c8d7', 'api', 2, 2), replicaSet('shop', 'payments-6b4f9', 'payments', 2, 2))
  } else {
    pods.push(crashing, pulling)
    deployments.push(deployment('shop', 'api', 2, 1), deployment('shop', 'payments', 2, 0))
    replicaSets.push(replicaSet('shop', 'api-5c8d7', 'api', 2, 1), replicaSet('shop', 'payments-6b4f9', 'payments', 2, 0))
  }

  const event = (name, pod, reason, message, count) => ({
    metadata: meta('shop', name),
    involvedObject: { kind: 'Pod', name: pod, namespace: 'shop' },
    reason,
    message,
    count,
    type: 'Warning',
    lastTimestamp: '2026-12-02T09:55:00Z',
  })
  
  const events = fixed
    ? []
    : [
        event('e1', 'api-5c8d7-x2k9q', 'BackOff', 'Back-off restarting failed container api in pod api-5c8d7-x2k9q', 41),
        event('e2', 'payments-6b4f9-m7t2p', 'Failed', 'Failed to pull image "registry.example.com/shop/payments:v2.4.l": pull access denied, repository does not exist or may require authorization', 9),
        event('e3', 'payments-6b4f9-m7t2p', 'BackOff', 'Back-off pulling image "registry.example.com/shop/payments:v2.4.l"', 22),
      ]

  return {
    '/version': { gitVersion: 'v1.36.5+k3s1', platform: 'linux/amd64' },
    '/api': { kind: 'APIVersions', versions: ['v1'] },
    '/apis': { kind: 'APIGroupList', groups: [] },
    '/api/v1/namespaces': list('NamespaceList', ['shop', 'kube-system'].map((name) => ({ metadata: { name } }))),
    '/api/v1/nodes': list('NodeList', [node('cp-1', ['control-plane', 'etcd'], true), node('worker-1', ['worker'], true), node('worker-2', ['worker'], fixed)]),
    '/api/v1/pods': list('PodList', pods),
    '/apis/apps/v1/deployments': list('DeploymentList', deployments),
    '/apis/apps/v1/replicasets': list('ReplicaSetList', replicaSets),
    '/api/v1/events': list('EventList', events),
  }
}

// startCluster is a function that starts a pretend Kubernetes API server on the specified port.
export async function startCluster(port) {
  let fixed = false

  const server = http.createServer((request, response) => {
    const path = request.url.split('?')[0]
    const namespaced = path.match(/^\/(?:api\/v1|apis\/apps\/v1)\/namespaces\/([^/]+)\/(pods|deployments|replicasets|events)$/)
    let body = state(fixed)[path]

    if (namespaced) {
      const [, namespace, kind] = namespaced
      const all = state(fixed)[{ pods: '/api/v1/pods', deployments: '/apis/apps/v1/deployments', replicasets: '/apis/apps/v1/replicasets', events: '/api/v1/events' }[kind]]
      body = { ...all, items: all.items.filter((item) => item.metadata.namespace === namespace) }
    }

    response.setHeader('Content-Type', 'application/json')
    response.statusCode = body ? 200 : 404
    response.end(JSON.stringify(body ?? { kind: 'Status', status: 'Failure', code: 404, reason: 'NotFound' }))
  })

  await new Promise((resolve) => server.listen(port, '127.0.0.1', resolve))

  return {
    fix: () => {
      fixed = true
    },
    reset: () => {
      fixed = false
    },
    close: () => new Promise((resolve) => server.close(resolve)),
  }
}
