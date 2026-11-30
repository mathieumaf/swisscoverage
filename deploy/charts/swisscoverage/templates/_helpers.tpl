{{/* The labels of every resource of the release. */}}
{{- define "swisscoverage.labels" -}}
app.kubernetes.io/name: swisscoverage
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/part-of: swisscoverage
app.kubernetes.io/managed-by: {{ .Release.Service }}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version }}
{{- end -}}

{{/*
The environment of a program that connects to the database as a role: the
address of the primary, over TLS checked against the cluster's own
authority, and the role's name and password from its secret, which the
driver reads from PGUSER and PGPASSWORD.
*/}}
{{- define "swisscoverage.databaseEnv" -}}
- name: DATABASE_URL
  value: {{ printf "postgres://%s-rw:5432/swisscoverage?sslmode=verify-full&sslrootcert=/etc/swisscoverage/database/ca.crt" .root.Values.database.cluster | quote }}
- name: PGUSER
  valueFrom:
    secretKeyRef:
      name: {{ .secret }}
      key: username
- name: PGPASSWORD
  valueFrom:
    secretKeyRef:
      name: {{ .secret }}
      key: password
{{- end -}}

{{/* The authority that signed the database's certificate. */}}
{{- define "swisscoverage.databaseCA" -}}
- name: database-ca
  secret:
    secretName: {{ printf "%s-ca" .Values.database.cluster }}
    items:
      - key: ca.crt
        path: ca.crt
{{- end -}}

{{/* What every container of the chart runs with. */}}
{{- define "swisscoverage.containerSecurity" -}}
allowPrivilegeEscalation: false
readOnlyRootFilesystem: true
capabilities:
  drop: [ALL]
{{- end -}}

{{- define "swisscoverage.podSecurity" -}}
runAsNonRoot: true
runAsUser: 65532
runAsGroup: 65532
seccompProfile:
  type: RuntimeDefault
{{- end -}}

{{/* What selects the pods of one component: api, web, ingest or migrate. */}}
{{- define "swisscoverage.selector" -}}
app.kubernetes.io/name: swisscoverage
app.kubernetes.io/instance: {{ .root.Release.Name }}
app.kubernetes.io/component: {{ .component }}
{{- end -}}

{{/* The secret of a role's password: the value given, or `<cluster>-<role>`. */}}
{{- define "swisscoverage.roleSecret" -}}
{{- .value | default (printf "%s-%s" .root.Values.database.cluster .role) -}}
{{- end -}}

{{/* The images, which a release must name. */}}
{{- define "swisscoverage.backendImage" -}}
{{- required "images.backend names the backend image" .Values.images.backend -}}
{{- end -}}
{{- define "swisscoverage.webImage" -}}
{{- required "images.web names the web image" .Values.images.web -}}
{{- end -}}

{{/* The address of the API inside the cluster, which the website's server calls. */}}
{{- define "swisscoverage.apiService" -}}
{{- printf "%s-api" .Release.Name -}}
{{- end -}}

{{/* Egress to the cluster's DNS, which every program needs to find the others. */}}
{{- define "swisscoverage.egressDNS" -}}
- to:
    - namespaceSelector:
        matchLabels:
          kubernetes.io/metadata.name: {{ .Values.networkPolicy.dnsNamespace }}
      podSelector:
        {{- toYaml .Values.networkPolicy.dnsPods | nindent 8 }}
  ports:
    - protocol: UDP
      port: 53
    - protocol: TCP
      port: 53
{{- end -}}

{{/* Egress to the database's instances. */}}
{{- define "swisscoverage.egressDatabase" -}}
- to:
    - podSelector:
        matchLabels:
          cnpg.io/cluster: {{ .Values.database.cluster }}
  ports:
    - protocol: TCP
      port: 5432
{{- end -}}

{{/* Ingress from the Gateway's proxies. */}}
{{- define "swisscoverage.ingressGateway" -}}
- namespaceSelector:
    matchLabels:
      kubernetes.io/metadata.name: {{ .Values.networkPolicy.gatewayNamespace }}
  podSelector:
    {{- toYaml .Values.networkPolicy.gatewayPods | nindent 4 }}
{{- end -}}
