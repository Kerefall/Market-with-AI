// Очертания страницы, пока загружаются товары.
export function CardsSkeleton({ count = 8 }: { count?: number }) {
  return (
    <div className="shop-product-grid" aria-hidden="true">
      {Array.from({ length: count }, (_, index) => (
        <div key={index} className="shop-skeleton-card">
          <span />
          <i />
          <i />
        </div>
      ))}
    </div>
  );
}

export function StoreSkeleton() {
  return (
    <div className="shop-skeleton" aria-hidden="true">
      <div className="shop-skeleton-banner" />
      <CardsSkeleton />
    </div>
  );
}
