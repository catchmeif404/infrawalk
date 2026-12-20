import * as T from 'three';

const shell = new T.BoxGeometry(1, 1, 1);
const border = new T.EdgesGeometry(shell);

// A single shared unit cube per volume. The transparent surfaces never write
// depth or participate in picking. The far walls carry more tint than the near ones.
export function enclosure(kind: string) {
  const isVpc = kind === 'vpc',
    isCluster = kind === 'cluster';
  const group = new T.Group();
  const wall = new T.ShaderMaterial({
    transparent: true,
    depthWrite: false,
    side: T.DoubleSide,
    uniforms: { opening: { value: 0 }, tint: { value: new T.Color() }, intensity: { value: 1 } },
    vertexShader: `
      varying vec3 local;
      varying vec3 face;
      void main(){
        local=position;
        face=normal;
        gl_Position=projectionMatrix*modelViewMatrix*vec4(position,1.);
      }`,
    fragmentShader: `
      varying vec3 local;
      varying vec3 face;
      uniform vec3 tint;
      uniform float intensity;
      uniform float opening;
      void main(){
        vec3 d=0.5-abs(local)+abs(face);
        float gap=min(min(d.x,d.y),d.z);
        float rim=1.-smoothstep(0.,max(0.001,1.1*fwidth(gap)),gap);
        float edge=exp(-gap*28.);
        float side=1.-abs(face.y);
        float alpha=mix(.018,gl_FrontFacing?.042:.095,side);
        alpha+=edge*.085+rim*.36;
        // Cut away the roof and near faces while looking into a room.
        if(face.y>0.5 || gl_FrontFacing) alpha*=1.-opening;
        gl_FragColor=vec4(tint,alpha*intensity);
        #include <colorspace_fragment>
      }`,
  });
  const line = new T.LineBasicMaterial({ transparent: true, depthWrite: false });
  const outline = new T.LineSegments(border, line);
  outline.renderOrder = 2;
  group.add(new T.Mesh(shell, wall), outline);
  function style(light: boolean, focus: boolean, dim: boolean) {
    const color = isVpc
      ? light
        ? '#174dd9'
        : '#649aff'
      : isCluster
        ? light
          ? '#6260a7'
          : '#bfcbf8'
        : light
          ? '#007e8e'
          : '#4ee2d4';
    line.color.set(color);
    wall.uniforms.tint.value.set(color);
    line.opacity = dim ? 0.22 : focus ? 1 : isCluster ? 0.45 : 0.84;
    wall.uniforms.intensity.value = dim ? 0.22 : focus ? 2 : isCluster ? 0.52 : 1;
  }
  return {
    group,
    style,
    open: (k: number) => {
      wall.uniforms.opening.value = k;
      outline.visible = k < 0.55;
    },
    tint: () => '#' + line.color.getHexString(),
  };
}
