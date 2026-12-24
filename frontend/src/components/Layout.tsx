import { Link, NavLink, Outlet, useNavigate } from 'react-router-dom'
import { useAuth, useAuthActions } from '../lib/useAuth'
import Logo from './Logo'
import SearchBox from './SearchBox'
import SlowNotice from './SlowNotice'

export default function Layout() {
  const { user, isLoading } = useAuth()
  const { signOut } = useAuthActions()
  const navigate = useNavigate()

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
