declare module 'virtual:brand-icons' {
  export type BrandIconData = {
    width: number
    height: number
    body: string
    monochrome?: boolean
  }
  export const brandIcons: Record<string, BrandIconData>
}
