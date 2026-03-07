export function VoteResultBar({
  yes,
  no,
  abstain,
  notLogged,
  excused,
  passed,
}: {
  yes: number;
  no: number;
  abstain: number;
  notLogged: number;
  excused: number;
  passed: boolean;
}) {
  const total = yes + no + abstain + notLogged + excused;
  if (total === 0) return null;

  const pct = (n: number) => `${((n / total) * 100).toFixed(1)}%`;

  return (
    <div>
      <div className="mb-1 flex h-5 overflow-hidden rounded-full">
        {yes > 0 && (
          <div
            className="bg-green-500 transition-all"
            style={{ width: pct(yes) }}
            title={`Ano: ${yes}`}
          />
        )}
        {no > 0 && (
          <div
            className="bg-red-500 transition-all"
            style={{ width: pct(no) }}
            title={`Ne: ${no}`}
          />
        )}
        {abstain > 0 && (
          <div
            className="bg-yellow-400 transition-all"
            style={{ width: pct(abstain) }}
            title={`Zdržel se: ${abstain}`}
          />
        )}
        {notLogged > 0 && (
          <div
            className="bg-gray-300 transition-all"
            style={{ width: pct(notLogged) }}
            title={`Nepřihlášen: ${notLogged}`}
          />
        )}
        {excused > 0 && (
          <div
            className="bg-gray-200 transition-all"
            style={{ width: pct(excused) }}
            title={`Omluven: ${excused}`}
          />
        )}
      </div>
      <div className="flex flex-wrap gap-x-4 gap-y-1 text-xs text-gray-600">
        <span>
          <span className="mr-1 inline-block h-2 w-2 rounded-full bg-green-500" />
          Ano: {yes}
        </span>
        <span>
          <span className="mr-1 inline-block h-2 w-2 rounded-full bg-red-500" />
          Ne: {no}
        </span>
        <span>
          <span className="mr-1 inline-block h-2 w-2 rounded-full bg-yellow-400" />
          Zdržel se: {abstain}
        </span>
        <span>
          <span className="mr-1 inline-block h-2 w-2 rounded-full bg-gray-300" />
          Nepřihlášen: {notLogged}
        </span>
        <span>
          <span className="mr-1 inline-block h-2 w-2 rounded-full bg-gray-200" />
          Omluven: {excused}
        </span>
        <span className="ml-auto font-medium">
          {passed ? (
            <span className="text-green-700">✓ Přijato</span>
          ) : (
            <span className="text-red-700">✗ Zamítnuto</span>
          )}
        </span>
      </div>
    </div>
  );
}
