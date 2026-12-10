// 服务注册中心接口契约：标准 CRUD（后端已走 crud 基线，见 domain/svcregistry）。
import { useRestApi } from '@/composables/useRestApi'

export interface ServiceRegistry {
  ID: number
  ServiceKey: string
  ServiceName: string
  UnifiedPort: number
  ProviderNode: string
  InternalPort: number
  /** local=客户端本机 ssh -L；remote=SSH 服务器侧 ssh -R */
  ExposeMode: 'local' | 'remote'
  Category: string
  SecureLevel: string
  /** 1=active 0=disabled */
  Status: number
  GatewayHint: string
  Remarks: string
  CreatedAt: string
  UpdatedAt: string
}

const rest = useRestApi<ServiceRegistry>('service-registries')

export const svcRegistryApi = {
  ...rest,
}
