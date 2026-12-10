import sqlite3
conn = sqlite3.connect(r'D:\project\chaos\chaos-lib\chaos-go\data\chaos.db')
cur = conn.cursor()
cur.execute("SELECT name FROM sqlite_master WHERE type='table' ORDER BY name")
tables = [r[0] for r in cur.fetchall()]
print('All tables:', tables)

for t in ['service_registry', 'port_forwards', 'ssh_connections']:
    if t in tables:
        cur.execute(f'SELECT count(*) FROM {t}')
        print(f'{t}: {cur.fetchone()[0]} rows')
    else:
        print(f'{t}: NOT EXISTS')

if 'service_registry' in tables:
    cur.execute('SELECT unified_port, provider_node, service_key, status FROM service_registry ORDER BY unified_port')
    for r in cur.fetchall():
        print(f'  {r[0]:>6}  {r[1]:<18} {r[2]:<25} status={r[3]}')
