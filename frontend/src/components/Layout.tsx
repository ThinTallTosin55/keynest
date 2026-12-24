import { Link, NavLink, Outlet, useNavigate } from 'react-router-dom'
import { useCartCount } from '../lib/cart'
import { useAuth, useAuthActions } from '../lib/useAuth'
import Logo from './Logo'
import SearchBox from './SearchBox'
import SlowNotice from './SlowNotice'

export default function Layout() {
  const { user, isLoading } = useAuth()
  const { signOut } = useAuthActions()
  const navigate = useNavigate()
  const cartCount = useCartCount()

  return (
    <>
      <div className="demo-banner">Demo project for the Eneba internship. Not affiliated with Eneba.</div>
      <SlowNotice />
      <header className="header">
        <div className="container header-inner">
          <Link to="/" className="header-logo" aria-label="KeyNest home">
            <Logo />
          </Link>
          <SearchBox />
          <nav className="header-nav" aria-label="Main">
            <NavLink to="/store">Store</NavLink>
            {user && <NavLink to="/orders">Orders</NavLink>}
            <NavLink to="/cart" className="cart-link" aria-label={`Cart, ${cartCount} ${cartCount === 1 ? 'item' : 'items'}`}>
              <svg viewBox="0 0 24 24" width="20" height="20" aria-hidden="true">
                <path d="M3 4h2l2.4 11.2a2 2 0 0 0 2 1.6h7.7a2 2 0 0 0 2-1.5L21 8H6.2" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" />
                <circle cx="10" cy="20.5" r="1.3" fill="currentColor" />
                <circle cx="17" cy="20.5" r="1.3" fill="currentColor" />
              </svg>
              Cart
              {cartCount > 0 && <span className="cart-count">{cartCount}</span>}
            </NavLink>
            {!isLoading &&
              (user ? (
                <button
                  className="nav-button"
                  title={`Signed in as ${user.email}`}
                  onClick={async () => {
                    await signOut()
                    navigate('/')
                  }}
                >
                  Sign out
                </button>
              ) : (
                <NavLink to="/signin">Sign in</NavLink>
              ))}
          </nav>
        </div>
      </header>
      <main className="container main">
        <Outlet />
      </main>
      <footer className="footer">
        <div className="container">
          KeyNest is a demo built for an internship assignment. Keys are fake and no real payments are taken.
        </div>
      </footer>
    </>
  )
}
