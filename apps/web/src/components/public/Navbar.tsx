import { Link } from "@tanstack/react-router";
import { useState } from "react";

export function Navbar() {
  const [isMobileMenuOpen, setIsMobileMenuOpen] = useState(false);

  const toggleMenu = () => setIsMobileMenuOpen(!isMobileMenuOpen);
  const closeMenu = () => setIsMobileMenuOpen(false);

  return (
    <header className="sticky top-0 z-50 w-full border-b border-skin-dark bg-skin/90 backdrop-blur-md">
      <div className="container mx-auto flex h-16 items-center justify-between px-4 md:px-6">
        <Link to="/" className="flex items-center gap-2" onClick={closeMenu}>
          <span className="font-serif text-xl font-bold tracking-tight text-text-primary">
            Sněmovna<span className="text-accent italic"> pro lidi</span>
          </span>
        </Link>

        {/* Desktop Navigation */}
        <nav className="hidden md:flex gap-6">
          <a
            href="/#o-projektu"
            className="text-sm font-medium text-text-muted transition-colors hover:text-accent-dark"
          >
            O projektu
          </a>
          <Link
            to="/schuze"
            className="text-sm font-medium text-text-muted transition-colors hover:text-accent-dark"
          >
            Všechny schůze
          </Link>
          <Link
            to="/zasedaci-poradek"
            className="text-sm font-medium text-text-muted transition-colors hover:text-accent-dark"
          >
            Zasedací pořádek
          </Link>
        </nav>

        {/* Mobile Menu Button */}
        <button
          className="md:hidden flex items-center justify-center p-2 text-text-muted hover:text-accent-dark transition-colors focus:outline-none"
          onClick={toggleMenu}
          aria-label="Toggle mobile menu"
        >
          {isMobileMenuOpen ? (
            <svg
              xmlns="http://www.w3.org/2000/svg"
              width="24"
              height="24"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              strokeWidth="2"
              strokeLinecap="round"
              strokeLinejoin="round"
            >
              <path d="M18 6 6 18" />
              <path d="m6 6 12 12" />
            </svg>
          ) : (
            <svg
              xmlns="http://www.w3.org/2000/svg"
              width="24"
              height="24"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              strokeWidth="2"
              strokeLinecap="round"
              strokeLinejoin="round"
            >
              <line x1="4" x2="20" y1="12" y2="12" />
              <line x1="4" x2="20" y1="6" y2="6" />
              <line x1="4" x2="20" y1="18" y2="18" />
            </svg>
          )}
        </button>
      </div>

      {/* Mobile Navigation Dropdown */}
      {isMobileMenuOpen && (
        <div className="md:hidden absolute top-16 left-0 right-0 w-full border-b border-skin-dark bg-skin shadow-lg">
          <div className="container mx-auto px-4 py-4 flex flex-col gap-4">
            <a
              href="/#o-projektu"
              className="text-base font-medium text-text-muted transition-colors hover:text-accent-dark"
              onClick={closeMenu}
            >
              O projektu
            </a>
            <Link
              to="/schuze"
              className="text-base font-medium text-text-muted transition-colors hover:text-accent-dark"
              onClick={closeMenu}
            >
              Všechny schůze
            </Link>
            <Link
              to="/zasedaci-poradek"
              className="text-base font-medium text-text-muted transition-colors hover:text-accent-dark"
              onClick={closeMenu}
            >
              Zasedací pořádek
            </Link>
          </div>
        </div>
      )}
    </header>
  );
}
