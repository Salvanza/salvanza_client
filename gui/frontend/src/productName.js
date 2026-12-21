// The brand's short product name (Brand.short_title), for messages outside
// App.jsx: App sets it when the brand is loaded.
let name = 'Salvanza'

export function setProductName(brand) {
  const n = brand && (brand.short_title || brand.title)
  if (n) name = n
}

export function productName() {
  return name
}
