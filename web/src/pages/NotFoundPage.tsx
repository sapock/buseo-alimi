import { Link } from "react-router";

export function NotFoundPage() {
  return (
    <div className="py-16 text-center">
      <p className="text-lg font-semibold">없는 화면이에요.</p>
      <Link to="/" className="mt-3 inline-block text-brand-700 underline">
        처음으로
      </Link>
    </div>
  );
}
