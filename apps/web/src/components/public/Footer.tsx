import { Link } from "@tanstack/react-router";
import { useApiConfig } from "../../lib/apiConfig";

export function Footer() {
  const { data: apiConfig } = useApiConfig();

  return (
    <footer className="mt-12 border-t border-skin-dark bg-skin-light py-10">
      <div className="container mx-auto flex flex-col items-center justify-between gap-6 px-4 md:flex-row md:px-6">
        <div className="flex flex-col items-center gap-2 md:items-start">
          <span className="font-serif text-lg font-bold text-text-primary">
            Sněmovna<span className="text-accent italic"> pro lidi</span>
          </span>
          <p className="text-center text-sm text-text-muted md:text-left">
            Projekt zpřístupňující složitá politická jednání každému občanu.{" "}
            <br className="hidden md:inline" />
            Nezávislé a automatizované shrnutí z veřejných dat PSP ČR.
          </p>
        </div>
        <div className="flex flex-col items-center gap-4 md:items-end">
          <div className="flex gap-4">
            {apiConfig?.read_only === false && (
              <Link
                to="/admin"
                className="text-xs text-text-muted hover:text-accent"
              >
                Administrace
              </Link>
            )}
            <a
              href="https://github.com/Slimey-dev/nku-26"
              target="_blank"
              rel="noreferrer"
              className="text-xs text-text-muted hover:text-accent"
            >
              GitHub Zdroj
            </a>
          </div>
          <p className="text-xs text-text-muted">
            &copy; {new Date().getFullYear()} Vytvořeno na hackathonu NKU26.
            Data: psp.cz, hlidacstatu.cz, NKOD
          </p>
          <p className="text-xs text-text-muted italic max-w-xs text-center md:text-right">
            Shrnutí jsou generována umělou inteligencí a je třeba na to brát ohled.
          </p>
        </div>
      </div>
    </footer>
  );
}
